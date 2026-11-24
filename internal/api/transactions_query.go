package api

import (
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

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
	if v := q.Get("direction"); v != "" {
		kind := domain.LabelKind(strings.ToLower(strings.TrimSpace(v)))
		if !kind.Valid() {
			return f, domain.Invalid("direction", "direction must be in or out")
		}
		f.Direction = kind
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
	_ = cw.Write([]string{
		"id", "account_id", "account_name", "posted_on", "transacted_on",
		"amount", "currency", "payee", "memo", "label_name", "excluded", "source", "pending", "reviewed", "needs_review", "review_reason", "original_amount_minor", "original_currency", "fx_rate",
	})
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
			domain.CSVCell(t.AccountName),
			t.PostedOn,
			transactedOn,
			domain.FormatMinor(t.AmountMinor),
			t.Currency,
			domain.CSVCell(t.Payee),
			domain.CSVCell(t.Memo),
			domain.CSVCell(labelName),
			strconv.FormatBool(t.Excluded),
			t.Source,
			strconv.FormatBool(t.Pending),
			strconv.FormatBool(t.Reviewed),
			strconv.FormatBool(t.NeedsReview),
			domain.CSVCell(t.ReviewReason),
			origAmt,
			t.OriginalCurrency,
			t.FxRate,
		})
	}
	cw.Flush()
}
