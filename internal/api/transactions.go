package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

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
	if req.Currency != nil &&
		strings.ToUpper(strings.TrimSpace(*req.Currency)) != account.Currency {
		writeError(
			w,
			domain.Invalid("currency", "currency must match the account currency"),
		)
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

const maxBulkDelete = 1000

func (a *api) bulkDeleteTransactions(w http.ResponseWriter, r *http.Request) {
	var req bulkDeleteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if len(req.IDs) > maxBulkDelete {
		writeError(w, domain.Invalid("ids", "too many ids in one request"))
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
