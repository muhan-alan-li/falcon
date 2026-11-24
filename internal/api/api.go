// Package api serves the JSON API and the web client.
package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/muhan-alan-li/falcon/internal/access"
	"github.com/muhan-alan-li/falcon/internal/classify"
	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/domain"
	"github.com/muhan-alan-li/falcon/internal/plaid"
)

// Options configures the API handler.
type Options struct {
	// DevUserEmail is the user for a request with no Cloudflare Access token.
	// The server uses it for local development only.
	DevUserEmail string
	// AllowedEmails limits the app to these verified emails. An empty list
	// admits nobody. The server refuses to start with an empty list.
	AllowedEmails []string
	// ConnectionsEmails limits the Connections view to these emails.
	// Other users see the Import view. An empty list disables Connections.
	ConnectionsEmails []string
	// Plaid serves the Plaid routes. It is nil when Plaid is off.
	Plaid *plaid.Service
	// Classify queues label jobs. It is nil when classification is off.
	Classify *classify.Worker
}

type linkTokenRateLimiter struct {
	mu          sync.Mutex
	windowStart time.Time
	counts      map[int64]int
}

func newLinkTokenRateLimiter() *linkTokenRateLimiter {
	return &linkTokenRateLimiter{
		windowStart: time.Now().UTC().Truncate(time.Minute),
		counts:      map[int64]int{},
	}
}

// Allow reports whether the user can call link-token. It allows 10 calls per minute.
func (l *linkTokenRateLimiter) Allow(userID int64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	nowWindow := time.Now().UTC().Truncate(time.Minute)
	if nowWindow.After(l.windowStart) {
		l.windowStart = nowWindow
		l.counts = map[int64]int{}
	}
	c := l.counts[userID]
	if c >= 10 {
		return false
	}
	l.counts[userID] = c + 1
	return true
}

type api struct {
	st            *db.Store
	devUserEmail  string
	allowed       map[string]struct{}
	connections   map[string]struct{}
	plaid         *plaid.Service
	classify      *classify.Worker
	linkTokenRate *linkTokenRateLimiter
}

type userKey struct{}

// New returns the API handler. It serves paths that start with /api/v1.
func New(st *db.Store, opts Options) http.Handler {
	a := &api{
		st:            st,
		devUserEmail:  strings.ToLower(strings.TrimSpace(opts.DevUserEmail)),
		allowed:       emailSet(opts.AllowedEmails),
		connections:   emailSet(opts.ConnectionsEmails),
		plaid:         opts.Plaid,
		classify:      opts.Classify,
		linkTokenRate: newLinkTokenRateLimiter(),
	}
	r := chi.NewRouter()

	// Webhook has no user session, no Access token check done here, no same-origin check.
	r.Post("/api/v1/plaid/webhook", a.plaidWebhook)

	r.Group(func(r chi.Router) {
		r.Use(a.withUser)

		r.Get("/api/v1/health", a.health)
		r.Get("/api/v1/auth/me", a.me)

		r.Get("/api/v1/accounts", a.listAccounts)
		r.Post("/api/v1/accounts", a.createAccount)
		r.Patch("/api/v1/accounts/{id}", a.renameAccount)

		r.Get("/api/v1/formats", a.listFormats)

		r.Get("/api/v1/labels", a.listLabels)
		r.Post("/api/v1/labels", a.createLabel)
		r.Patch("/api/v1/labels/{id}", a.renameLabel)
		r.Delete("/api/v1/labels/{id}", a.deleteLabel)

		r.Get("/api/v1/transactions", a.listTransactions)
		r.Post("/api/v1/transactions", a.createTransaction)
		r.Get("/api/v1/transactions/export.csv", a.exportTransactionsCSV)
		r.Post("/api/v1/transactions/bulk-delete", a.bulkDeleteTransactions)
		r.Post("/api/v1/transactions/generate-labels", a.generateLabels)
		r.Get("/api/v1/transactions/{id}", a.getTransaction)
		r.Patch("/api/v1/transactions/{id}", a.patchTransaction)
		r.Delete("/api/v1/transactions/{id}", a.deleteTransaction)

		r.Get("/api/v1/dashboard", a.dashboard)
		r.Get("/api/v1/dashboard/months", a.dashboardMonths)
		r.Get("/api/v1/budgets", a.listBudgets)
		r.Put("/api/v1/budgets/{id}", a.setBudget)
		r.Delete("/api/v1/budgets/{id}", a.deleteBudget)
		r.Get("/api/v1/imports", a.listImports)
		r.Post("/api/v1/imports", a.createImport)

		// Plaid routes (require user session).
		r.Post("/api/v1/plaid/link-token", a.plaidLinkToken)
		r.Post("/api/v1/plaid/exchange", a.plaidExchange)
		r.Get("/api/v1/plaid/items", a.plaidListItems)
		r.Post("/api/v1/plaid/items/{id}/accounts", a.plaidMapAccounts)
		r.Post("/api/v1/plaid/items/{id}/update-link", a.plaidUpdateLink)
		r.Post("/api/v1/plaid/items/{id}/update-complete", a.plaidUpdateComplete)
		r.Post("/api/v1/plaid/transactions/{id}/resolve", a.plaidResolveTransaction)
		r.Delete("/api/v1/plaid/items/{id}", a.plaidUnlinkItem)
	})

	return r
}

func (a *api) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// emailSet builds a lookup set from a list of emails. The set is empty when
// the list is empty, and an empty set admits nobody.
func emailSet(emails []string) map[string]struct{} {
	set := make(map[string]struct{}, len(emails))
	for _, email := range emails {
		email = strings.ToLower(strings.TrimSpace(email))
		if email != "" {
			set[email] = struct{}{}
		}
	}
	return set
}

// allows reports whether the app admits the email. The allow-list is the
// second gate: Cloudflare decides who gets a token, the app decides who may
// use it.
func (a *api) allows(email string) bool {
	_, ok := a.allowed[strings.ToLower(strings.TrimSpace(email))]
	return ok
}

// withUser resolves the caller identity and stores the user in the context.
// It uses the verified Cloudflare Access email. When the request has no token,
// it uses the development user.
//
// The email must be in the allow-list and it must already map to a user. The
// server never creates a user here. An email that passes the allow-list but
// has no user record is refused, and the request writes nothing.
func (a *api) withUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		email := ""
		if id, ok := access.FromContext(r.Context()); ok {
			// A verified identity must carry an email. Do not fall back to the
			// development user when the token has no email claim.
			email = id.Email
		} else {
			email = a.devUserEmail
		}
		if email == "" {
			writeErrorCode(w, http.StatusUnauthorized, "unauthorized",
				"sign in through Cloudflare Access to use this app")
			return
		}
		if !a.allows(email) {
			writeErrorCode(w, http.StatusForbidden, "not_allowed",
				"this account is not allowed to use this app")
			return
		}
		user, err := a.st.UserByEmail(r.Context(), email)
		if errors.Is(err, domain.ErrNotFound) {
			// The allow-list admits this email, but no user record maps it.
			// Refuse without a write. Provisioning is an explicit operator step.
			writeErrorCode(w, http.StatusForbidden, "not_provisioned",
				"this account has no user record; the operator must add it")
			return
		}
		if err != nil {
			writeError(w, err)
			return
		}
		ctx := context.WithValue(r.Context(), userKey{}, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func userFrom(r *http.Request) (domain.User, bool) {
	u, ok := r.Context().Value(userKey{}).(domain.User)
	return u, ok
}

func (a *api) me(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r)
	if !ok {
		writeErrorCode(w, http.StatusUnauthorized, "unauthorized", "no user in the request")
		return
	}
	users, err := a.st.ListUsers(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, domain.Session{
		User:               user,
		Users:              users,
		PlaidEnabled:       a.plaidAvailable(),
		ConnectionsEnabled: a.connectionsEnabled(user),
		ClassifyEnabled:    a.classify != nil,
	})
}
