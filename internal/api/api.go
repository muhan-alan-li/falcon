package api

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/muhan-alan-li/falcon/internal/access"
	"github.com/muhan-alan-li/falcon/internal/config"
	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/domain"
	"github.com/muhan-alan-li/falcon/internal/importer"
	"github.com/muhan-alan-li/falcon/internal/plaid"
)

const maxUploadBytes = 64 << 20

// Options configures the API handler.
type Options struct {
	// DevUserEmail is the user for a request with no Cloudflare Access token.
	// The server uses it for local development only.
	DevUserEmail string
	// Plaid is the Plaid service. The API agent adds the routes that use it.
	Plaid *plaid.Service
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
	plaid         *plaid.Service
	linkTokenRate *linkTokenRateLimiter
}

type userKey struct{}

// New returns the API handler. It serves paths that start with /api/v1.
func New(st *db.Store, opts Options) http.Handler {
	a := &api{st: st, devUserEmail: opts.DevUserEmail, plaid: opts.Plaid, linkTokenRate: newLinkTokenRateLimiter()}
	r := chi.NewRouter()

	// Webhook has no user session, no Access token check done here, no same-origin check.
	r.Post("/api/v1/plaid/webhook", a.plaidWebhook)

	r.Group(func(r chi.Router) {
		r.Use(a.withUser)

		r.Get("/api/v1/health", a.health)
		r.Get("/api/v1/auth/me", a.me)

		r.Get("/api/v1/accounts", a.listAccounts)
		r.Post("/api/v1/accounts", a.createAccount)

		r.Get("/api/v1/formats", a.listFormats)

		r.Get("/api/v1/labels", a.listLabels)
		r.Post("/api/v1/labels", a.createLabel)
		r.Patch("/api/v1/labels/{id}", a.renameLabel)
		r.Delete("/api/v1/labels/{id}", a.deleteLabel)

		r.Get("/api/v1/transactions", a.listTransactions)
		r.Post("/api/v1/transactions", a.createTransaction)
		r.Get("/api/v1/transactions/export.csv", a.exportTransactionsCSV)
		r.Post("/api/v1/transactions/bulk-delete", a.bulkDeleteTransactions)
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

// withUser resolves the caller identity and stores the user in the context.
// It uses the verified Cloudflare Access email. When the request has no token,
// it uses the development user.
func (a *api) withUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		email := ""
		if id, ok := access.FromContext(r.Context()); ok {
			email = id.Email
		}
		if email == "" {
			email = a.devUserEmail
		}
		if email == "" {
			writeErrorCode(w, http.StatusUnauthorized, "unauthorized",
				"sign in through Cloudflare Access to use this app")
			return
		}
		user, err := a.st.EnsureUser(r.Context(), email)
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
		User:         user,
		Users:        users,
		PlaidEnabled: a.plaidAvailable(),
	})
}

// readUser returns the user scope of a read request. A request with no user_id
// uses the caller. Any signed-in user can view any user.
func (a *api) readUser(w http.ResponseWriter, r *http.Request) (int64, bool) {
	current, ok := userFrom(r)
	if !ok {
		writeErrorCode(w, http.StatusUnauthorized, "unauthorized", "no user in the request")
		return 0, false
	}
	raw := strings.TrimSpace(r.URL.Query().Get("user_id"))
	if raw == "" {
		return current.ID, true
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, domain.Invalid("user_id", "invalid value"))
		return 0, false
	}
	if _, err := a.st.GetUser(r.Context(), id); err != nil {
		writeError(w, err)
		return 0, false
	}
	return id, true
}

// bodyUser returns the user scope of a write request. A zero userID uses the
// caller. A write for another user is forbidden.
func (a *api) bodyUser(w http.ResponseWriter, r *http.Request, userID int64) (int64, bool) {
	current, ok := userFrom(r)
	if !ok {
		writeErrorCode(w, http.StatusUnauthorized, "unauthorized", "no user in the request")
		return 0, false
	}
	if userID <= 0 {
		userID = current.ID
	}
	if userID != current.ID {
		writeErrorCode(w, http.StatusForbidden, "forbidden", "you can only change your own data")
		return 0, false
	}
	if _, err := a.st.GetUser(r.Context(), userID); err != nil {
		writeError(w, err)
		return 0, false
	}
	return userID, true
}

func (a *api) requireOwnUser(w http.ResponseWriter, r *http.Request, userID int64) bool {
	current, ok := userFrom(r)
	if !ok {
		writeErrorCode(w, http.StatusUnauthorized, "unauthorized", "no user in the request")
		return false
	}
	if userID != current.ID {
		writeErrorCode(w, http.StatusForbidden, "forbidden", "you can only change your own data")
		return false
	}
	return true
}

// checkAccountOwner verifies that the caller owns the account.
func (a *api) checkAccountOwner(w http.ResponseWriter, r *http.Request, accountID int64) (int64, bool) {
	userID, err := a.st.UserForAccount(r.Context(), accountID)
	if err != nil {
		writeError(w, err)
		return 0, false
	}
	if !a.requireOwnUser(w, r, userID) {
		return 0, false
	}
	return userID, true
}

// checkLabelOwner verifies that the caller owns the label.
func (a *api) checkLabelOwner(w http.ResponseWriter, r *http.Request, labelID int64) (int64, bool) {
	userID, err := a.st.UserForLabel(r.Context(), labelID)
	if err != nil {
		writeError(w, err)
		return 0, false
	}
	if !a.requireOwnUser(w, r, userID) {
		return 0, false
	}
	return userID, true
}

// checkTransactionOwner verifies that the caller owns the transaction.
func (a *api) checkTransactionOwner(w http.ResponseWriter, r *http.Request, transactionID int64) (int64, bool) {
	userID, err := a.st.UserForTransaction(r.Context(), transactionID)
	if err != nil {
		writeError(w, err)
		return 0, false
	}
	if !a.requireOwnUser(w, r, userID) {
		return 0, false
	}
	return userID, true
}

func mustUser(r *http.Request) domain.User {
	u, _ := userFrom(r)
	return u
}

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	code := "internal_error"
	status := http.StatusInternalServerError
	msg := "internal error"
	var v *domain.ValidationError
	switch {
	case errors.As(err, &v):
		status = http.StatusBadRequest
		code = "validation_error"
		msg = v.Error()
	case errors.Is(err, domain.ErrValidation):
		status = http.StatusBadRequest
		code = "validation_error"
		msg = err.Error()
	case errors.Is(err, domain.ErrNotFound):
		status = http.StatusNotFound
		code = "not_found"
		msg = "not found"
	case errors.Is(err, domain.ErrConflict):
		status = http.StatusConflict
		code = "conflict"
		msg = "conflict"
	}
	var body errorBody
	body.Error.Code = code
	body.Error.Message = msg
	writeJSON(w, status, body)
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return domain.Invalid("body", "invalid JSON body")
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return domain.Invalid("body", "invalid JSON body")
	}
	return nil
}

func parseID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, domain.Invalid("id", "invalid id")
	}
	return id, nil
}

// Accounts

type accountRequest struct {
	UserID   int64  `json:"user_id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Currency string `json:"currency"`
	Format   string `json:"format"`
}

func (a *api) listAccounts(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.readUser(w, r)
	if !ok {
		return
	}
	accts, err := a.st.ListAccounts(r.Context(), userID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": accts})
}

func (a *api) createAccount(w http.ResponseWriter, r *http.Request) {
	var req accountRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	userID, ok := a.bodyUser(w, r, req.UserID)
	if !ok {
		return
	}
	acct, err := a.st.CreateAccount(r.Context(), domain.Account{
		UserID:   userID,
		Name:     req.Name,
		Type:     domain.AccountType(req.Type),
		Currency: req.Currency,
		Format:   req.Format,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, acct)
}

// Labels

type labelRequest struct {
	UserID int64  `json:"user_id"`
	Name   string `json:"name"`
}

func (a *api) listLabels(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.readUser(w, r)
	if !ok {
		return
	}
	labels, err := a.st.ListLabels(r.Context(), userID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"labels": labels})
}

func (a *api) createLabel(w http.ResponseWriter, r *http.Request) {
	var req labelRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	userID, ok := a.bodyUser(w, r, req.UserID)
	if !ok {
		return
	}
	label, err := a.st.CreateLabel(r.Context(), userID, req.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, label)
}

func (a *api) renameLabel(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if _, ok := a.checkLabelOwner(w, r, id); !ok {
		return
	}
	var req labelRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	label, err := a.st.RenameLabel(r.Context(), id, req.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, label)
}

func (a *api) deleteLabel(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if _, ok := a.checkLabelOwner(w, r, id); !ok {
		return
	}
	if err := a.st.DeleteLabel(r.Context(), id); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Transactions

type transactionCreateRequest struct {
	AccountID    int64   `json:"account_id"`
	PostedOn     string  `json:"posted_on"`
	TransactedOn *string `json:"transacted_on"`
	AmountMinor  int64   `json:"amount_minor"`
	Currency     *string `json:"currency"`
	Payee        string  `json:"payee"`
	Memo         string  `json:"memo"`
	LabelID      *int64  `json:"label_id"`
	Excluded     bool    `json:"excluded"`
}

func (a *api) createTransaction(w http.ResponseWriter, r *http.Request) {
	var req transactionCreateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if req.AccountID == 0 {
		writeError(w, domain.Invalid("account_id", "account_id is required"))
		return
	}
	if _, ok := a.checkAccountOwner(w, r, req.AccountID); !ok {
		return
	}
	account, err := a.st.GetAccount(r.Context(), req.AccountID)
	if err != nil {
		writeError(w, err)
		return
	}
	if req.Currency != nil && strings.ToUpper(strings.TrimSpace(*req.Currency)) != account.Currency {
		writeError(w, domain.Invalid("currency", "currency must match the account currency"))
		return
	}
	t := domain.Transaction{
		AccountID:    req.AccountID,
		PostedOn:     req.PostedOn,
		TransactedOn: req.TransactedOn,
		AmountMinor:  req.AmountMinor,
		Payee:        req.Payee,
		Memo:         req.Memo,
		LabelID:      req.LabelID,
		Excluded:     req.Excluded,
	}
	created, err := a.st.CreateTransaction(r.Context(), t)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (a *api) getTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	t, err := a.st.GetTransaction(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (a *api) patchTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if _, ok := a.checkTransactionOwner(w, r, id); !ok {
		return
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, domain.Invalid("body", "invalid JSON body"))
		return
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		writeError(w, domain.Invalid("body", "invalid JSON body"))
		return
	}
	var p domain.TransactionPatch
	if v, ok := fields["account_id"]; ok {
		var n int64
		if err := json.Unmarshal(v, &n); err != nil || n <= 0 {
			writeError(w, domain.Invalid("account_id", "invalid value"))
			return
		}
		p.AccountID = &n
	}
	if v, ok := fields["posted_on"]; ok {
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			writeError(w, domain.Invalid("posted_on", "invalid value"))
			return
		}
		p.PostedOn = &s
	}
	if v, ok := fields["transacted_on"]; ok {
		if string(v) == "null" {
			p.ClearTransactedOn = true
		} else {
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				writeError(w, domain.Invalid("transacted_on", "invalid value"))
				return
			}
			p.TransactedOn = &s
		}
	}
	if v, ok := fields["amount_minor"]; ok {
		var n int64
		if err := json.Unmarshal(v, &n); err != nil {
			writeError(w, domain.Invalid("amount_minor", "invalid value"))
			return
		}
		p.AmountMinor = &n
	}
	if v, ok := fields["payee"]; ok {
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			writeError(w, domain.Invalid("payee", "invalid value"))
			return
		}
		p.Payee = &s
	}
	if v, ok := fields["memo"]; ok {
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			writeError(w, domain.Invalid("memo", "invalid value"))
			return
		}
		p.Memo = &s
	}
	if v, ok := fields["label_id"]; ok {
		if string(v) == "null" {
			p.ClearLabel = true
		} else {
			var n int64
			if err := json.Unmarshal(v, &n); err != nil {
				writeError(w, domain.Invalid("label_id", "invalid value"))
				return
			}
			p.LabelID = &n
		}
	}
	if v, ok := fields["excluded"]; ok {
		var b bool
		if err := json.Unmarshal(v, &b); err != nil {
			writeError(w, domain.Invalid("excluded", "invalid value"))
			return
		}
		p.Excluded = &b
	}
	if v, ok := fields["reviewed"]; ok {
		var b bool
		if err := json.Unmarshal(v, &b); err != nil {
			writeError(w, domain.Invalid("reviewed", "invalid value"))
			return
		}
		p.Reviewed = &b
	}
	updated, err := a.st.UpdateTransaction(r.Context(), id, p)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (a *api) deleteTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if _, ok := a.checkTransactionOwner(w, r, id); !ok {
		return
	}
	if err := a.st.SoftDeleteTransaction(r.Context(), id); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type bulkDeleteRequest struct {
	IDs []int64 `json:"ids"`
}

func (a *api) bulkDeleteTransactions(w http.ResponseWriter, r *http.Request) {
	var req bulkDeleteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	for _, id := range req.IDs {
		if _, ok := a.checkTransactionOwner(w, r, id); !ok {
			return
		}
	}
	n, err := a.st.SoftDeleteTransactions(r.Context(), req.IDs)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"deleted": n})
}

func parseTransactionFilter(r *http.Request) (domain.TransactionFilter, error) {
	q := r.URL.Query()
	f := domain.TransactionFilter{
		From:  q.Get("from"),
		To:    q.Get("to"),
		Query: q.Get("q"),
		Sort:  q.Get("sort"),
		Limit: 100,
	}
	if v := q.Get("account_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return f, domain.Invalid("account_id", "invalid value")
		}
		f.AccountID = &id
	}
	if v := q.Get("label_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return f, domain.Invalid("label_id", "invalid value")
		}
		f.LabelID = &id
	}
	if q.Get("unlabeled") == "1" {
		f.Unlabeled = true
	}
	if v := q.Get("excluded"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return f, domain.Invalid("excluded", "invalid value")
		}
		f.Excluded = &b
	}
	if v := q.Get("pending"); v != "" {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "all":
			// no filter
		case "posted":
			f.Pending = boolPtr(false)
		case "pending":
			f.Pending = boolPtr(true)
		default:
			return f, domain.Invalid("pending", "invalid value")
		}
	}
	if v := q.Get("needs_review"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return f, domain.Invalid("needs_review", "invalid value")
		}
		f.NeedsReview = &b
	}
	if v := q.Get("reviewed"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return f, domain.Invalid("reviewed", "invalid value")
		}
		f.Reviewed = &b
	}
	if q.Get("include_deleted") == "1" {
		f.IncludeDeleted = true
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return f, domain.Invalid("limit", "invalid value")
		}
		if n > 500 {
			n = 500
		}
		f.Limit = n
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return f, domain.Invalid("offset", "invalid value")
		}
		f.Offset = n
	}
	return f, nil
}

func (a *api) listTransactions(w http.ResponseWriter, r *http.Request) {
	f, err := parseTransactionFilter(r)
	if err != nil {
		writeError(w, err)
		return
	}
	userID, ok := a.readUser(w, r)
	if !ok {
		return
	}
	f.UserID = userID
	page, err := a.st.ListTransactions(r.Context(), f)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (a *api) exportTransactionsCSV(w http.ResponseWriter, r *http.Request) {
	f, err := parseTransactionFilter(r)
	if err != nil {
		writeError(w, err)
		return
	}
	userID, ok := a.readUser(w, r)
	if !ok {
		return
	}
	f.UserID = userID
	f.Limit = 0
	f.Offset = 0
	page, err := a.st.ListTransactions(r.Context(), f)
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv")
	w.WriteHeader(http.StatusOK)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"id", "account_id", "account_name", "posted_on", "transacted_on",
		"amount", "currency", "payee", "memo", "label_name", "excluded", "source", "pending", "reviewed", "needs_review", "review_reason", "original_amount_minor", "original_currency", "fx_rate"})
	for _, t := range page.Transactions {
		transactedOn := ""
		if t.TransactedOn != nil {
			transactedOn = *t.TransactedOn
		}
		labelName := ""
		if t.LabelName != nil {
			labelName = *t.LabelName
		}
		origAmt := ""
		if t.OriginalAmountMinor != nil {
			origAmt = strconv.FormatInt(*t.OriginalAmountMinor, 10)
		}
		_ = cw.Write([]string{
			strconv.FormatInt(t.ID, 10),
			strconv.FormatInt(t.AccountID, 10),
			t.AccountName,
			t.PostedOn,
			transactedOn,
			domain.FormatMinor(t.AmountMinor),
			t.Currency,
			t.Payee,
			t.Memo,
			labelName,
			strconv.FormatBool(t.Excluded),
			t.Source,
			strconv.FormatBool(t.Pending),
			strconv.FormatBool(t.Reviewed),
			strconv.FormatBool(t.NeedsReview),
			t.ReviewReason,
			origAmt,
			t.OriginalCurrency,
			t.FxRate,
		})
	}
	cw.Flush()
}

func (a *api) listFormats(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"formats": importer.Formats()})
}

func (a *api) listImports(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.readUser(w, r)
	if !ok {
		return
	}
	imports, err := a.st.ListImports(r.Context(), userID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"imports": imports})
}

type importResponse struct {
	Import   domain.Import `json:"import"`
	RowCount int           `json:"row_count"`
}

func (a *api) createImport(w http.ResponseWriter, r *http.Request) {
	if r.ContentLength > maxUploadBytes {
		writeErrorCode(w, http.StatusRequestEntityTooLarge, "file_too_large",
			"file is too large; the maximum is 64 MiB")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		if isBodyTooLarge(err) {
			writeErrorCode(w, http.StatusRequestEntityTooLarge, "file_too_large",
				"file is too large; the maximum is 64 MiB")
			return
		}
		writeError(w, domain.Invalid("body", "request must use multipart/form-data"))
		return
	}
	defer r.MultipartForm.RemoveAll()

	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, domain.Invalid("file", "file is required"))
		return
	}
	defer file.Close()

	accountID, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("account_id")), 10, 64)
	if err != nil || accountID <= 0 {
		writeError(w, domain.Invalid("account_id", "account_id is required"))
		return
	}
	periodStart := strings.TrimSpace(r.FormValue("period_start"))
	periodEnd := strings.TrimSpace(r.FormValue("period_end"))
	if periodStart == "" {
		writeError(w, domain.Invalid("period_start", "period_start is required"))
		return
	}
	if periodEnd == "" {
		writeError(w, domain.Invalid("period_end", "period_end is required"))
		return
	}
	if err := domain.ValidateDate(periodStart, "period_start"); err != nil {
		writeError(w, err)
		return
	}
	if err := domain.ValidateDate(periodEnd, "period_end"); err != nil {
		writeError(w, err)
		return
	}
	if periodStart > periodEnd {
		writeError(w, domain.Invalid("period", "period start is after period end"))
		return
	}

	acct, err := a.st.GetAccount(r.Context(), accountID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, domain.Invalid("account_id", "account does not exist"))
			return
		}
		writeError(w, err)
		return
	}
	if acct.PlaidLinked {
		writeErrorCode(w, http.StatusConflict, "plaid_account_linked", "account is linked to plaid")
		return
	}
	if _, ok := a.checkAccountOwner(w, r, accountID); !ok {
		return
	}

	data, err := io.ReadAll(file)
	if err != nil {
		if isBodyTooLarge(err) {
			writeErrorCode(w, http.StatusRequestEntityTooLarge, "file_too_large",
				"file is too large; the maximum is 64 MiB")
			return
		}
		writeError(w, err)
		return
	}
	if len(data) > maxUploadBytes {
		writeErrorCode(w, http.StatusRequestEntityTooLarge, "file_too_large",
			"file is too large; the maximum is 64 MiB")
		return
	}

	res, err := importer.Run(r.Context(), a.st, config.Config{DataDir: filepath.Dir(a.st.Path)}, importer.Options{
		Data:        data,
		FileName:    header.Filename,
		AccountID:   accountID,
		UserID:      acct.UserID,
		PeriodStart: &periodStart,
		PeriodEnd:   &periodEnd,
	})
	if err != nil {
		if errors.Is(err, domain.ErrPlaidAccountLinked) {
			writeErrorCode(w, http.StatusConflict, "plaid_account_linked", "account is linked to plaid")
			return
		}
		var dup *importer.DuplicateError
		if errors.As(err, &dup) {
			writeErrorCode(w, http.StatusConflict, "duplicate_hash", dup.Error())
			return
		}
		writeErrorCode(w, http.StatusBadRequest, "import_failed", err.Error())
		return
	}

	imp, err := a.st.GetImport(r.Context(), res.ImportID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, importResponse{Import: imp, RowCount: res.RowCount})
}

func writeErrorCode(w http.ResponseWriter, status int, code, message string) {
	var body errorBody
	body.Error.Code = code
	body.Error.Message = message
	writeJSON(w, status, body)
}

func boolPtr(b bool) *bool { return &b }

func (a *api) plaidAvailable() bool {
	return a.plaid != nil && a.plaid.Available()
}

func (a *api) requirePlaid(w http.ResponseWriter) bool {
	if !a.plaidAvailable() {
		writeErrorCode(w, http.StatusServiceUnavailable, "plaid_disabled", "plaid is disabled")
		return false
	}
	return true
}

func writePlaidError(w http.ResponseWriter, err error) {
	var pe *plaid.APIError
	if errors.As(err, &pe) {
		writeErrorCode(w, pe.Status, pe.Code, pe.Message)
		return
	}
	var ve *domain.ValidationError
	if errors.As(err, &ve) {
		writeErrorCode(w, http.StatusBadRequest, "validation_error", ve.Error())
		return
	}
	if errors.Is(err, domain.ErrPlaidAccountLinked) {
		writeErrorCode(w, http.StatusConflict, "plaid_account_linked", "the account is linked to plaid")
		return
	}
	if errors.Is(err, domain.ErrConflict) {
		writeErrorCode(w, http.StatusConflict, "conflict", "conflict")
		return
	}
	if errors.Is(err, domain.ErrNotFound) {
		writeErrorCode(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	writeError(w, err)
}

func isBodyTooLarge(err error) bool {
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr)
}

// Plaid handlers

type plaidLinkTokenRequest struct {
	UserID int64 `json:"user_id"`
}

type plaidExchangeRequest struct {
	UserID      int64  `json:"user_id"`
	PublicToken string `json:"public_token"`
}

func (a *api) plaidLinkToken(w http.ResponseWriter, r *http.Request) {
	if !a.requirePlaid(w) {
		return
	}
	var req plaidLinkTokenRequest
	if err := decodeJSON(r, &req); err != nil {
		writePlaidError(w, err)
		return
	}
	if _, ok := a.bodyUser(w, r, req.UserID); !ok {
		return
	}
	user, ok := userFrom(r)
	if !ok {
		writeErrorCode(w, http.StatusUnauthorized, "unauthorized", "no user in the request")
		return
	}
	if !a.linkTokenRate.Allow(user.ID) {
		writeErrorCode(w, http.StatusTooManyRequests, "rate_limited", "too many link token requests")
		return
	}
	resp, err := a.plaid.CreateLinkToken(r.Context(), user.ID)
	if err != nil {
		writePlaidError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, resp)
}

func (a *api) plaidListItems(w http.ResponseWriter, r *http.Request) {
	if !a.requirePlaid(w) {
		return
	}
	userID, ok := a.readUser(w, r)
	if !ok {
		return
	}
	items, err := a.plaid.ListItems(r.Context(), userID)
	if err != nil {
		writePlaidError(w, err)
		return
	}
	if items == nil {
		items = []domain.PlaidItemView{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

type plaidMapAccountsRequest struct {
	Accounts []domain.PlaidMapping `json:"accounts"`
}

func (a *api) plaidMapAccounts(w http.ResponseWriter, r *http.Request) {
	if !a.requirePlaid(w) {
		return
	}
	itemID, err := parseID(r)
	if err != nil {
		writePlaidError(w, err)
		return
	}
	itemUser, err := a.plaid.ItemUser(r.Context(), itemID)
	if err != nil {
		writePlaidError(w, err)
		return
	}
	if !a.requireOwnUser(w, r, itemUser) {
		return
	}
	var req plaidMapAccountsRequest
	if err := decodeJSON(r, &req); err != nil {
		writePlaidError(w, err)
		return
	}
	accounts, job, err := a.plaid.MapAccounts(r.Context(), itemID, req.Accounts)
	if err != nil {
		writePlaidError(w, err)
		return
	}
	if accounts == nil {
		accounts = []domain.Account{}
	}
	writeJSON(w, http.StatusCreated, map[string]any{"accounts": accounts, "job_id": job.ID, "status": "queued"})
}

func (a *api) plaidUpdateLink(w http.ResponseWriter, r *http.Request) {
	if !a.requirePlaid(w) {
		return
	}
	itemID, err := parseID(r)
	if err != nil {
		writePlaidError(w, err)
		return
	}
	itemUser, err := a.plaid.ItemUser(r.Context(), itemID)
	if err != nil {
		writePlaidError(w, err)
		return
	}
	if !a.requireOwnUser(w, r, itemUser) {
		return
	}
	resp, err := a.plaid.UpdateLink(r.Context(), itemID)
	if err != nil {
		writePlaidError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, resp)
}

func (a *api) plaidUpdateComplete(w http.ResponseWriter, r *http.Request) {
	if !a.requirePlaid(w) {
		return
	}
	itemID, err := parseID(r)
	if err != nil {
		writePlaidError(w, err)
		return
	}
	itemUser, err := a.plaid.ItemUser(r.Context(), itemID)
	if err != nil {
		writePlaidError(w, err)
		return
	}
	if !a.requireOwnUser(w, r, itemUser) {
		return
	}
	// decode empty object (optional but be tolerant)
	var body map[string]any
	if r.ContentLength > 0 {
		if err := decodeJSON(r, &body); err != nil {
			writePlaidError(w, err)
			return
		}
	}
	job, err := a.plaid.UpdateComplete(r.Context(), itemID)
	if err != nil {
		writePlaidError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job_id": job.ID, "status": "queued"})
}

type plaidResolveRequest struct {
	AmountMinor int64  `json:"amount_minor"`
	FxRate      string `json:"fx_rate"`
}

func (a *api) plaidResolveTransaction(w http.ResponseWriter, r *http.Request) {
	if !a.requirePlaid(w) {
		return
	}
	txID, err := parseID(r)
	if err != nil {
		writePlaidError(w, err)
		return
	}
	if _, ok := a.checkTransactionOwner(w, r, txID); !ok {
		return
	}
	var req plaidResolveRequest
	if err := decodeJSON(r, &req); err != nil {
		writePlaidError(w, err)
		return
	}
	tx, err := a.plaid.ResolveTransaction(r.Context(), txID, req.AmountMinor, req.FxRate)
	if err != nil {
		writePlaidError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tx)
}

func (a *api) plaidWebhook(w http.ResponseWriter, r *http.Request) {
	if a.plaid == nil || !a.plaid.Available() {
		writeErrorCode(w, http.StatusServiceUnavailable, "plaid_disabled", "plaid is disabled")
		return
	}
	if a.plaid.Webhook == nil {
		writeErrorCode(w, http.StatusServiceUnavailable, "plaid_disabled", "plaid is disabled")
		return
	}
	payload, err := a.plaid.Webhook.VerifyRequest(r.Context(), r)
	if err != nil {
		var werr *plaid.WebhookVerificationError
		if errors.As(err, &werr) {
			if werr.Status == http.StatusUnauthorized {
				writeErrorCode(w, http.StatusUnauthorized, "plaid_webhook_invalid", "webhook verification failed")
				return
			}
			writeErrorCode(w, http.StatusInternalServerError, "plaid_webhook_invalid", "webhook verification failed")
			return
		}
		writeErrorCode(w, http.StatusInternalServerError, "plaid_webhook_invalid", "webhook verification failed")
		return
	}
	if err := a.plaid.HandleWebhook(r.Context(), payload); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusOK)
	w.Write([]byte{})
}

func (a *api) plaidUnlinkItem(w http.ResponseWriter, r *http.Request) {
	if !a.requirePlaid(w) {
		return
	}
	itemID, err := parseID(r)
	if err != nil {
		writePlaidError(w, err)
		return
	}
	itemUser, err := a.plaid.ItemUser(r.Context(), itemID)
	if err != nil {
		writePlaidError(w, err)
		return
	}
	if !a.requireOwnUser(w, r, itemUser) {
		return
	}
	if err := a.plaid.Unlink(r.Context(), itemID); err != nil {
		writePlaidError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) plaidExchange(w http.ResponseWriter, r *http.Request) {
	if !a.requirePlaid(w) {
		return
	}
	var req plaidExchangeRequest
	if err := decodeJSON(r, &req); err != nil {
		writePlaidError(w, err)
		return
	}
	if _, ok := a.bodyUser(w, r, req.UserID); !ok {
		return
	}
	user, ok := userFrom(r)
	if !ok {
		writeErrorCode(w, http.StatusUnauthorized, "unauthorized", "no user in the request")
		return
	}
	if strings.TrimSpace(req.PublicToken) == "" {
		writePlaidError(w, domain.Invalid("public_token", "public_token is required"))
		return
	}
	item, accounts, err := a.plaid.Exchange(r.Context(), user.ID, req.PublicToken)
	if err != nil {
		writePlaidError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"item": item, "accounts": accounts})
}
