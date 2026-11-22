package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/muhan-alan-li/falcon/internal/domain"
	"github.com/muhan-alan-li/falcon/internal/plaid"
)

func (a *api) plaidAvailable() bool {
	return a.plaid != nil && a.plaid.Available()
}

// connectionsEnabled reports whether the signed-in user sees the Connections view.
// Plaid must be available and the user email must be in the list.
func (a *api) connectionsEnabled(user domain.User) bool {
	if !a.plaidAvailable() {
		return false
	}
	email := strings.ToLower(strings.TrimSpace(user.Email))
	_, ok := a.connections[email]
	return ok
}

func (a *api) requirePlaid(w http.ResponseWriter) bool {
	if !a.plaidAvailable() {
		writeErrorCode(
			w,
			http.StatusServiceUnavailable,
			"plaid_disabled",
			"plaid is disabled",
		)
		return false
	}
	return true
}

type plaidLinkTokenRequest struct {
	UserID int64 `json:"user_id"`
}

type plaidExchangeRequest struct {
	UserID      int64  `json:"user_id"`
	PublicToken string `json:"public_token"`
}

// ownPlaidItem parses the {id} path parameter and checks that the item belongs
// to the caller. It writes the failure and returns false when it does not.
func (a *api) ownPlaidItem(w http.ResponseWriter, r *http.Request) (int64, bool) {
	if !a.requirePlaid(w) {
		return 0, false
	}
	itemID, err := parseID(r)
	if err != nil {
		writePlaidError(w, err)
		return 0, false
	}
	itemUser, err := a.plaid.ItemUser(r.Context(), itemID)
	if err != nil {
		writePlaidError(w, err)
		return 0, false
	}
	if !a.requireOwnUser(w, r, itemUser) {
		return 0, false
	}
	return itemID, true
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
		writeErrorCode(
			w,
			http.StatusTooManyRequests,
			"rate_limited",
			"too many link token requests",
		)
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
	itemID, ok := a.ownPlaidItem(w, r)
	if !ok {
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
	writeJSON(
		w,
		http.StatusCreated,
		map[string]any{"accounts": accounts, "job_id": job.ID, "status": "queued"},
	)
}

func (a *api) plaidUpdateLink(w http.ResponseWriter, r *http.Request) {
	itemID, ok := a.ownPlaidItem(w, r)
	if !ok {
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
	itemID, ok := a.ownPlaidItem(w, r)
	if !ok {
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
		writeErrorCode(
			w,
			http.StatusServiceUnavailable,
			"plaid_disabled",
			"plaid is disabled",
		)
		return
	}
	if a.plaid.Webhook == nil {
		writeErrorCode(
			w,
			http.StatusServiceUnavailable,
			"plaid_disabled",
			"plaid is disabled",
		)
		return
	}
	payload, err := a.plaid.Webhook.VerifyRequest(r.Context(), r)
	if err != nil {
		// A rejected signature is the caller's fault. Any other failure is ours.
		status := http.StatusInternalServerError
		var werr *plaid.WebhookVerificationError
		if errors.As(err, &werr) && werr.Status == http.StatusUnauthorized {
			status = http.StatusUnauthorized
		}
		writeErrorCode(w, status, "plaid_webhook_invalid", "webhook verification failed")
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
	itemID, ok := a.ownPlaidItem(w, r)
	if !ok {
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
