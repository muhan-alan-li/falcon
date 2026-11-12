package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/muhan-alan-li/falcon/internal/domain"
)

func (s *server) handleRoot(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/transactions", http.StatusFound)
}

func (s *server) handleTransactions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	f := parseFilter(r)
	offset := parseOffset(r)
	page, err := s.st.ListTransactions(ctx, f.toFilter(pageSize, offset))
	if err != nil {
		s.fail(w, err)
		return
	}
	accounts, err := s.st.ListAccounts(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	labels, err := s.st.ListLabels(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, http.StatusOK, "transactions", transactionsData{
		baseData:  baseData{Title: "Transactions", Nav: "transactions"},
		Accounts:  accounts,
		tableData: newTableData(page, f, labels),
	})
}

func (s *server) handleTransactionRows(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	f := parseFilter(r)
	offset := parseOffset(r)
	page, err := s.st.ListTransactions(ctx, f.toFilter(pageSize, offset))
	if err != nil {
		s.fail(w, err)
		return
	}
	labels, err := s.st.ListLabels(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.renderPartial(w, http.StatusOK, "table-region", newTableData(page, f, labels))
}

func (s *server) handleNewTransaction(w http.ResponseWriter, r *http.Request) {
	tx := domain.Transaction{PostedOn: time.Now().Format(domain.DateLayout)}
	s.showTransactionForm(w, r, http.StatusOK, "New transaction", "/transactions", tx, "")
}

func (s *server) handleEditTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	tx, err := s.st.GetTransaction(r.Context(), id)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.showTransactionForm(w, r, http.StatusOK, "Edit transaction",
		"/transactions/"+strconv.FormatInt(id, 10), tx, domain.FormatMinor(tx.AmountMinor))
}

func (s *server) handleCreateTransaction(w http.ResponseWriter, r *http.Request) {
	f, err := parseTransactionForm(r)
	if err != nil {
		s.showTransactionFormError(w, r, http.StatusBadRequest, "New transaction",
			"/transactions", f.transaction(), f.Amount, err.Error())
		return
	}
	if _, err := s.st.CreateTransaction(r.Context(), f.transaction()); err != nil {
		s.showTransactionFormError(w, r, statusFor(err), "New transaction",
			"/transactions", f.transaction(), f.Amount, err.Error())
		return
	}
	s.finishMutation(w, r)
}

func (s *server) handleUpdateTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	action := "/transactions/" + strconv.FormatInt(id, 10)
	f, err := parseTransactionForm(r)
	if err != nil {
		s.showTransactionFormError(w, r, http.StatusBadRequest, "Edit transaction",
			action, f.transaction(), f.Amount, err.Error())
		return
	}
	patch := domain.TransactionPatch{
		PostedOn:    &f.PostedOn,
		AmountMinor: &f.AmountMinor,
		Payee:       &f.Payee,
		Memo:        &f.Memo,
		Excluded:    &f.Excluded,
	}
	if f.TransactedOn != nil {
		patch.TransactedOn = f.TransactedOn
	} else {
		patch.ClearTransactedOn = true
	}
	if f.LabelID != nil {
		patch.LabelID = f.LabelID
	} else {
		patch.ClearLabel = true
	}
	if _, err := s.st.UpdateTransaction(r.Context(), id, patch); err != nil {
		tx := f.transaction()
		tx.ID = id
		s.showTransactionFormError(w, r, statusFor(err), "Edit transaction",
			action, tx, f.Amount, err.Error())
		return
	}
	s.finishMutation(w, r)
}

func (s *server) handleDeleteTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	if err := s.st.SoftDeleteTransaction(r.Context(), id); err != nil && !errors.Is(err, domain.ErrNotFound) {
		s.fail(w, err)
		return
	}
	s.finishMutation(w, r)
}

func (s *server) handleBulkDelete(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.fail(w, err)
		return
	}
	ids := make([]int64, 0, len(r.PostForm["ids"]))
	for _, raw := range r.PostForm["ids"] {
		id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err != nil {
			continue
		}
		ids = append(ids, id)
	}
	if _, err := s.st.SoftDeleteTransactions(r.Context(), ids); err != nil {
		s.fail(w, err)
		return
	}
	s.finishMutation(w, r)
}

func (s *server) handleSetLabel(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	if err := r.ParseForm(); err != nil {
		s.fail(w, err)
		return
	}
	patch := domain.TransactionPatch{}
	if raw := strings.TrimSpace(r.PostFormValue("label_id")); raw != "" {
		labelID, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			s.fail(w, domain.Invalid("label_id", "label is not valid"))
			return
		}
		patch.LabelID = &labelID
	} else {
		patch.ClearLabel = true
	}
	tx, err := s.st.UpdateTransaction(r.Context(), id, patch)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.renderRow(w, r, tx)
}

func (s *server) handleToggleExclude(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	ctx := r.Context()
	tx, err := s.st.GetTransaction(ctx, id)
	if err != nil {
		s.fail(w, err)
		return
	}
	excluded := !tx.Excluded
	tx, err = s.st.UpdateTransaction(ctx, id, domain.TransactionPatch{Excluded: &excluded})
	if err != nil {
		s.fail(w, err)
		return
	}
	s.renderRow(w, r, tx)
}

func (s *server) handleLabels(w http.ResponseWriter, r *http.Request) {
	labels, err := s.st.ListLabels(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, http.StatusOK, "labels", labelsData{
		baseData: baseData{Title: "Labels", Nav: "labels"},
		Labels:   labels,
	})
}

func (s *server) handleCreateLabel(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.fail(w, err)
		return
	}
	name := r.PostFormValue("name")
	if _, err := s.st.CreateLabel(r.Context(), name); err != nil {
		s.showLabels(w, r, statusFor(err), name, err.Error())
		return
	}
	http.Redirect(w, r, "/labels", http.StatusSeeOther)
}

func (s *server) handleRenameLabel(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	if err := r.ParseForm(); err != nil {
		s.fail(w, err)
		return
	}
	name := r.PostFormValue("name")
	if _, err := s.st.RenameLabel(r.Context(), id, name); err != nil {
		s.showLabels(w, r, statusFor(err), name, err.Error())
		return
	}
	http.Redirect(w, r, "/labels", http.StatusSeeOther)
}

func (s *server) handleDeleteLabel(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	if err := s.st.DeleteLabel(r.Context(), id); err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/labels", http.StatusSeeOther)
}

func (s *server) handleAccounts(w http.ResponseWriter, r *http.Request) {
	s.showAccounts(w, r, http.StatusOK, "", "chequing", "CAD", "")
}

func (s *server) handleCreateAccount(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.fail(w, err)
		return
	}
	name := r.PostFormValue("name")
	typ := r.PostFormValue("type")
	currency := r.PostFormValue("currency")
	_, err := s.st.CreateAccount(r.Context(), domain.Account{
		Name:     name,
		Type:     domain.AccountType(typ),
		Currency: currency,
	})
	if err != nil {
		s.showAccounts(w, r, statusFor(err), name, typ, currency, err.Error())
		return
	}
	http.Redirect(w, r, "/accounts", http.StatusSeeOther)
}

func (s *server) handleReports(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	month := strings.TrimSpace(r.URL.Query().Get("month"))
	if month == "" {
		month = time.Now().Format(domain.MonthLayout)
	}
	if err := domain.ValidateMonth(month); err != nil {
		s.fail(w, err)
		return
	}
	accountRaw := strings.TrimSpace(r.URL.Query().Get("account_id"))
	var accountID *int64
	if accountRaw != "" {
		id, err := strconv.ParseInt(accountRaw, 10, 64)
		if err != nil {
			s.fail(w, domain.Invalid("account_id", "account is not valid"))
			return
		}
		accountID = &id
	}
	report, err := s.st.SpendByLabel(ctx, month, accountID)
	if err != nil {
		s.fail(w, err)
		return
	}
	accounts, err := s.st.ListAccounts(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, http.StatusOK, "reports", reportsData{
		baseData:  baseData{Title: "Reports", Nav: "reports"},
		Month:     month,
		AccountID: accountRaw,
		Accounts:  accounts,
		Report:    report,
	})
}

func (s *server) handleImports(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	imports, err := s.st.ListImports(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	accounts, err := s.st.ListAccounts(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	names := make(map[int64]string, len(accounts))
	for _, a := range accounts {
		names[a.ID] = a.Name
	}
	views := make([]importView, len(imports))
	for i, imp := range imports {
		views[i] = importView{Import: imp, AccountName: names[imp.AccountID]}
	}
	s.render(w, http.StatusOK, "imports", importsData{
		baseData: baseData{Title: "Imports", Nav: "imports"},
		Imports:  views,
	})
}

func (s *server) showTransactionForm(w http.ResponseWriter, r *http.Request, status int, heading, action string, tx domain.Transaction, amount string) {
	s.showTransactionFormError(w, r, status, heading, action, tx, amount, "")
}

func (s *server) showTransactionFormError(w http.ResponseWriter, r *http.Request, status int, heading, action string, tx domain.Transaction, amount, message string) {
	ctx := r.Context()
	accounts, err := s.st.ListAccounts(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	labels, err := s.st.ListLabels(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, status, "transaction_form", transactionFormData{
		baseData: baseData{Title: heading, Nav: "transactions"},
		Heading:  heading,
		Action:   action,
		Tx:       tx,
		Amount:   amount,
		Accounts: accounts,
		Labels:   labels,
		Error:    message,
	})
}

func (s *server) showLabels(w http.ResponseWriter, r *http.Request, status int, name, message string) {
	labels, err := s.st.ListLabels(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, status, "labels", labelsData{
		baseData: baseData{Title: "Labels", Nav: "labels"},
		Labels:   labels,
		Name:     name,
		Error:    message,
	})
}

func (s *server) showAccounts(w http.ResponseWriter, r *http.Request, status int, name, typ, currency, message string) {
	accounts, err := s.st.ListAccounts(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, status, "accounts", accountsData{
		baseData: baseData{Title: "Accounts", Nav: "accounts"},
		Accounts: accounts,
		Name:     name,
		Type:     typ,
		Currency: currency,
		Error:    message,
	})
}

func (s *server) renderRow(w http.ResponseWriter, r *http.Request, tx domain.Transaction) {
	labels, err := s.st.ListLabels(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	s.renderPartial(w, http.StatusOK, "transaction-row", rowData{Tx: tx, Labels: labels})
}

// finishMutation returns the row list for HTMX and a redirect for a normal form.
func (s *server) finishMutation(w http.ResponseWriter, r *http.Request) {
	if isHTMX(r) {
		s.handleTransactionRows(w, r)
		return
	}
	http.Redirect(w, r, "/transactions", http.StatusSeeOther)
}

func (s *server) fail(w http.ResponseWriter, err error) {
	status := statusFor(err)
	if status == http.StatusInternalServerError {
		message := err.Error()
		s.render(w, status, "error", errorData{
			baseData: baseData{Title: http.StatusText(status)},
			Message:  "The server cannot complete the request: " + message,
		})
		return
	}
	s.render(w, status, "error", errorData{
		baseData: baseData{Title: http.StatusText(status)},
		Message:  err.Error(),
	})
}

func statusFor(err error) int {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, domain.ErrValidation):
		return http.StatusBadRequest
	case errors.Is(err, domain.ErrConflict):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

func isHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}

func parseOffset(r *http.Request) int {
	n, err := strconv.Atoi(r.URL.Query().Get("offset"))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, domain.Invalid("id", "id is not valid")
	}
	return id, nil
}

type transactionForm struct {
	AccountID    int64
	PostedOn     string
	TransactedOn *string
	Amount       string
	AmountMinor  int64
	Payee        string
	Memo         string
	LabelID      *int64
	Excluded     bool
}

func (f transactionForm) transaction() domain.Transaction {
	return domain.Transaction{
		AccountID:    f.AccountID,
		PostedOn:     f.PostedOn,
		TransactedOn: f.TransactedOn,
		AmountMinor:  f.AmountMinor,
		Payee:        f.Payee,
		Memo:         f.Memo,
		LabelID:      f.LabelID,
		Excluded:     f.Excluded,
	}
}

func parseTransactionForm(r *http.Request) (transactionForm, error) {
	if err := r.ParseForm(); err != nil {
		return transactionForm{}, err
	}
	f := transactionForm{
		PostedOn: strings.TrimSpace(r.PostFormValue("posted_on")),
		Amount:   strings.TrimSpace(r.PostFormValue("amount")),
		Payee:    strings.TrimSpace(r.PostFormValue("payee")),
		Memo:     r.PostFormValue("memo"),
		Excluded: r.PostFormValue("excluded") == "1",
	}
	if raw := strings.TrimSpace(r.PostFormValue("transacted_on")); raw != "" {
		f.TransactedOn = &raw
	}
	accountID, err := strconv.ParseInt(strings.TrimSpace(r.PostFormValue("account_id")), 10, 64)
	if err != nil {
		return f, domain.Invalid("account_id", "select an account")
	}
	f.AccountID = accountID
	if raw := strings.TrimSpace(r.PostFormValue("label_id")); raw != "" {
		labelID, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return f, domain.Invalid("label_id", "label is not valid")
		}
		f.LabelID = &labelID
	}
	amount, err := domain.ParseMinor(f.Amount)
	if err != nil {
		return f, err
	}
	f.AmountMinor = amount
	return f, nil
}
