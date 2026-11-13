package api

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/muhan-alan-li/falcon/internal/config"
	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/domain"
	"github.com/muhan-alan-li/falcon/internal/importer"
)

const maxUploadBytes = 64 << 20

type api struct {
	st *db.Store
}

// New returns the API handler. It serves paths that start with /api/v1.
func New(st *db.Store) http.Handler {
	a := &api{st: st}
	r := chi.NewRouter()

	r.Get("/api/v1/health", a.health)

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
	r.Get("/api/v1/budgets", a.listBudgets)
	r.Put("/api/v1/budgets/{id}", a.setBudget)
	r.Delete("/api/v1/budgets/{id}", a.deleteBudget)
	r.Get("/api/v1/imports", a.listImports)
	r.Post("/api/v1/imports", a.createImport)

	return r
}

func (a *api) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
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
	Name     string `json:"name"`
	Type     string `json:"type"`
	Currency string `json:"currency"`
	Format   string `json:"format"`
}

func (a *api) listAccounts(w http.ResponseWriter, r *http.Request) {
	accts, err := a.st.ListAccounts(r.Context())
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
	acct, err := a.st.CreateAccount(r.Context(), domain.Account{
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
	Name string `json:"name"`
}

func (a *api) listLabels(w http.ResponseWriter, r *http.Request) {
	labels, err := a.st.ListLabels(r.Context())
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
	label, err := a.st.CreateLabel(r.Context(), req.Name)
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
		"amount", "currency", "payee", "memo", "label_name", "excluded"})
	for _, t := range page.Transactions {
		transactedOn := ""
		if t.TransactedOn != nil {
			transactedOn = *t.TransactedOn
		}
		labelName := ""
		if t.LabelName != nil {
			labelName = *t.LabelName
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
		})
	}
	cw.Flush()
}

func (a *api) listFormats(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"formats": importer.Formats()})
}

func (a *api) listImports(w http.ResponseWriter, r *http.Request) {
	imports, err := a.st.ListImports(r.Context())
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

	if _, err := a.st.GetAccount(r.Context(), accountID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, domain.Invalid("account_id", "account does not exist"))
			return
		}
		writeError(w, err)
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
		PeriodStart: &periodStart,
		PeriodEnd:   &periodEnd,
	})
	if err != nil {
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

func isBodyTooLarge(err error) bool {
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr)
}
