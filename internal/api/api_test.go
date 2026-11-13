package api_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/muhan-alan-li/falcon/internal/api"
	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/domain"
)

func newHandler(t *testing.T) (*db.Store, http.Handler) {
	t.Helper()
	st, err := db.Open(filepath.Join(t.TempDir(), "budget.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return st, api.New(st)
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode: %v body=%s", err, rec.Body.String())
	}
	return v
}

func mustAccount(t *testing.T, st *db.Store, name string) domain.Account {
	t.Helper()
	a, err := st.CreateAccount(context.Background(), domain.Account{
		Name: name, Type: domain.AccountCreditCard, Currency: "CAD",
		Format: domain.FormatAmexCA,
	})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func mustLabel(t *testing.T, st *db.Store, name string) domain.Label {
	t.Helper()
	l, err := st.CreateLabel(context.Background(), name)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func mustTx(t *testing.T, st *db.Store, tx domain.Transaction) domain.Transaction {
	t.Helper()
	got, err := st.CreateTransaction(context.Background(), tx)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestHealth(t *testing.T) {
	_, h := newHandler(t)
	rec := doJSON(t, h, "GET", "/api/v1/health", nil)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	var out map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out["status"] != "ok" {
		t.Fatalf("want ok got %q", out["status"])
	}
}

func TestAccountCreateAndDuplicate(t *testing.T) {
	_, h := newHandler(t)
	rec := doJSON(t, h, "POST", "/api/v1/accounts", map[string]any{
		"name": "Amex", "type": "credit_card", "currency": "CAD", "format": "amex_ca",
	})
	if rec.Code != 201 {
		t.Fatalf("want 201 got %d: %s", rec.Code, rec.Body.String())
	}
	acct := decode[domain.Account](t, rec)
	if acct.Name != "Amex" || acct.ID == 0 {
		t.Fatalf("bad account: %+v", acct)
	}
	rec = doJSON(t, h, "POST", "/api/v1/accounts", map[string]any{
		"name": "Amex", "type": "credit_card", "currency": "CAD", "format": "amex_ca",
	})
	if rec.Code != 409 {
		t.Fatalf("want 409 got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestLabelCRUDAndDeleteClearsTransaction(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccount(t, st, "Amex")

	rec := doJSON(t, h, "POST", "/api/v1/labels", map[string]any{"name": "Food"})
	if rec.Code != 201 {
		t.Fatalf("want 201 got %d: %s", rec.Code, rec.Body.String())
	}
	label := decode[domain.Label](t, rec)

	rec = doJSON(t, h, "PATCH", "/api/v1/labels/"+itoa(label.ID), map[string]any{"name": "Groceries"})
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	renamed := decode[domain.Label](t, rec)
	if renamed.Name != "Groceries" {
		t.Fatalf("want Groceries got %q", renamed.Name)
	}

	mustTx(t, st, domain.Transaction{
		AccountID: acct.ID, PostedOn: "2026-10-28", AmountMinor: -1000,
		Payee: "Store", LabelID: &label.ID,
	})

	rec = doJSON(t, h, "DELETE", "/api/v1/labels/"+itoa(label.ID), nil)
	if rec.Code != 204 {
		t.Fatalf("want 204 got %d: %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, h, "GET", "/api/v1/transactions", nil)
	page := decode[domain.TransactionPage](t, rec)
	if len(page.Transactions) != 1 || page.Transactions[0].LabelID != nil {
		t.Fatalf("label not cleared: %+v", page.Transactions)
	}
}

func TestTransactionCreateCurrency(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccount(t, st, "Amex")

	rec := doJSON(t, h, "POST", "/api/v1/transactions", map[string]any{
		"account_id": acct.ID, "posted_on": "2026-10-28", "amount_minor": -1000,
		"payee": "Store", "memo": "", "label_id": nil, "excluded": false,
	})
	if rec.Code != 201 {
		t.Fatalf("want 201 got %d: %s", rec.Code, rec.Body.String())
	}
	tx := decode[domain.Transaction](t, rec)
	if tx.Currency != "CAD" {
		t.Fatalf("want CAD got %q", tx.Currency)
	}

	rec = doJSON(t, h, "POST", "/api/v1/transactions", map[string]any{
		"account_id": acct.ID, "posted_on": "2026-10-28", "amount_minor": -1000,
		"currency": "USD", "payee": "Store",
	})
	if rec.Code != 400 {
		t.Fatalf("want 400 got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestListFiltersAndTotals(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccount(t, st, "Amex")
	other := mustAccount(t, st, "Visa")
	food := mustLabel(t, st, "Food")

	mustTx(t, st, domain.Transaction{AccountID: acct.ID, PostedOn: "2026-10-01", AmountMinor: -1000, Payee: "Coffee", LabelID: &food.ID})
	mustTx(t, st, domain.Transaction{AccountID: acct.ID, PostedOn: "2026-10-15", AmountMinor: -2000, Payee: "Lunch", Excluded: true})
	mustTx(t, st, domain.Transaction{AccountID: acct.ID, PostedOn: "2026-11-01", AmountMinor: -300, Payee: "Tea"})
	mustTx(t, st, domain.Transaction{AccountID: other.ID, PostedOn: "2026-10-10", AmountMinor: -500, Payee: "Other"})

	rec := doJSON(t, h, "GET", "/api/v1/transactions?account_id="+itoa(acct.ID), nil)
	page := decode[domain.TransactionPage](t, rec)
	if page.TotalCount != 3 || page.IncludedCount != 2 || page.TotalMinor != -1300 {
		t.Fatalf("account totals: %+v", page)
	}

	rec = doJSON(t, h, "GET", "/api/v1/transactions?from=2026-10-01&to=2026-10-31", nil)
	page = decode[domain.TransactionPage](t, rec)
	if page.TotalCount != 3 {
		t.Fatalf("date range: %+v", page)
	}

	rec = doJSON(t, h, "GET", "/api/v1/transactions?q=cof", nil)
	page = decode[domain.TransactionPage](t, rec)
	if page.TotalCount != 1 {
		t.Fatalf("text search: %+v", page)
	}

	rec = doJSON(t, h, "GET", "/api/v1/transactions?label_id="+itoa(food.ID), nil)
	page = decode[domain.TransactionPage](t, rec)
	if page.TotalCount != 1 {
		t.Fatalf("label filter: %+v", page)
	}

	rec = doJSON(t, h, "GET", "/api/v1/transactions?unlabeled=1", nil)
	page = decode[domain.TransactionPage](t, rec)
	if page.TotalCount != 3 {
		t.Fatalf("unlabeled: %+v", page)
	}
}

func TestPatchSetAndClearLabel(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccount(t, st, "Amex")
	food := mustLabel(t, st, "Food")
	tx := mustTx(t, st, domain.Transaction{AccountID: acct.ID, PostedOn: "2026-10-28", AmountMinor: -1000, Payee: "Store"})

	rec := doJSON(t, h, "PATCH", "/api/v1/transactions/"+itoa(tx.ID), map[string]any{"label_id": food.ID})
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	got := decode[domain.Transaction](t, rec)
	if got.LabelID == nil || *got.LabelID != food.ID {
		t.Fatalf("label not set: %+v", got)
	}

	rec = doJSON(t, h, "PATCH", "/api/v1/transactions/"+itoa(tx.ID), map[string]any{"label_id": nil})
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	got = decode[domain.Transaction](t, rec)
	if got.LabelID != nil {
		t.Fatalf("label not cleared: %+v", got)
	}
}

func TestDeleteHidesTransaction(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccount(t, st, "Amex")
	tx := mustTx(t, st, domain.Transaction{AccountID: acct.ID, PostedOn: "2026-10-28", AmountMinor: -1000, Payee: "Store"})

	rec := doJSON(t, h, "DELETE", "/api/v1/transactions/"+itoa(tx.ID), nil)
	if rec.Code != 204 {
		t.Fatalf("want 204 got %d: %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, "GET", "/api/v1/transactions", nil)
	page := decode[domain.TransactionPage](t, rec)
	if page.TotalCount != 0 {
		t.Fatalf("expected hidden: %+v", page)
	}
}

func TestBulkDeleteReturnsCount(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccount(t, st, "Amex")
	tx1 := mustTx(t, st, domain.Transaction{AccountID: acct.ID, PostedOn: "2026-10-28", AmountMinor: -1000, Payee: "A"})
	tx2 := mustTx(t, st, domain.Transaction{AccountID: acct.ID, PostedOn: "2026-10-28", AmountMinor: -1000, Payee: "B"})
	rec := doJSON(t, h, "POST", "/api/v1/transactions/bulk-delete", map[string]any{"ids": []int64{tx1.ID, tx2.ID}})
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	var out map[string]int
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out["deleted"] != 2 {
		t.Fatalf("want 2 got %v", out)
	}
}

func TestExportCSV(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccount(t, st, "Amex")
	mustTx(t, st, domain.Transaction{AccountID: acct.ID, PostedOn: "2026-10-28", AmountMinor: -1234, Payee: "Store"})

	req := httptest.NewRequest("GET", "/api/v1/transactions/export.csv", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/csv") {
		t.Fatalf("bad content type: %q", ct)
	}
	rows, err := csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("want header+1 row got %d", len(rows))
	}
	if rows[0][0] != "id" || rows[0][5] != "amount" {
		t.Fatalf("bad header: %v", rows[0])
	}
	if rows[1][5] != "-12.34" {
		t.Fatalf("bad amount: %q", rows[1][5])
	}
}

func TestSpendReport(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccount(t, st, "Amex")
	food := mustLabel(t, st, "Food")
	mustTx(t, st, domain.Transaction{AccountID: acct.ID, PostedOn: "2026-10-01", AmountMinor: -1000, Payee: "A", LabelID: &food.ID})
	mustTx(t, st, domain.Transaction{AccountID: acct.ID, PostedOn: "2026-10-02", AmountMinor: -500, Payee: "B"})

	rec := doJSON(t, h, "GET", "/api/v1/reports/spend-by-label?month=2026-10", nil)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	report := decode[domain.SpendReport](t, rec)
	if report.Month != "2026-10" || report.TotalSpendMinor != 1500 || len(report.Rows) != 2 {
		t.Fatalf("bad report: %+v", report)
	}
}

func TestBadJSONReturns400(t *testing.T) {
	_, h := newHandler(t)
	req := httptest.NewRequest("POST", "/api/v1/accounts", strings.NewReader("{bad"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 400 {
		t.Fatalf("want 400 got %d: %s", rec.Code, rec.Body.String())
	}
}

func itoa(id int64) string {
	b, _ := json.Marshal(id)
	return string(b)
}

func TestDashboardAndBudgets(t *testing.T) {
	st, h := newHandler(t)
	ctx := context.Background()
	acct := mustAccount(t, st, "Amex")
	food := mustLabel(t, st, "Food")
	if _, err := st.SetBudget(ctx, food.ID, 10000); err != nil {
		t.Fatal(err)
	}
	end := time.Now().AddDate(0, 0, -1).Format(domain.DateLayout)
	start := end
	if _, err := st.CreateImport(ctx, domain.Import{
		AccountID:   acct.ID,
		FileName:    "period.csv",
		StoredPath:  "imports/period.csv",
		SHA256:      "api-period",
		PeriodStart: &start,
		PeriodEnd:   &end,
		ImportedAt:  time.Now().UTC(),
	}, nil); err != nil {
		t.Fatal(err)
	}
	mustTx(t, st, domain.Transaction{
		AccountID: acct.ID, PostedOn: end, AmountMinor: -15000,
		Payee: "Grocer", LabelID: &food.ID,
	})

	rec := doJSON(t, h, "GET", "/api/v1/dashboard", nil)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	var d struct {
		domain.Dashboard
		Periods []domain.Period `json:"periods"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if d.Period == nil || d.MoneyOut != 15000 || len(d.Categories) != 1 {
		t.Fatalf("unexpected dashboard: %+v", d)
	}
	if d.Categories[0].OverBudgetByMinor != 5000 || d.OverBudgetCount != 1 {
		t.Fatalf("unexpected budget status: %+v", d.Categories[0])
	}
	if len(d.Periods) != 1 {
		t.Fatalf("want one period, got %+v", d.Periods)
	}

	rec = doJSON(t, h, "GET", "/api/v1/budgets", nil)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d", rec.Code)
	}
	var budgets struct {
		Budgets []domain.Budget `json:"budgets"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &budgets); err != nil {
		t.Fatal(err)
	}
	if len(budgets.Budgets) != 1 || budgets.Budgets[0].AmountMinor != 10000 {
		t.Fatalf("unexpected budgets: %+v", budgets)
	}

	path := "/api/v1/budgets/" + strconv.FormatInt(food.ID, 10)
	rec = doJSON(t, h, "PUT", path, map[string]int64{"amount_minor": 20000})
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, "PUT", path, map[string]any{"amount_minor": nil})
	if rec.Code != 204 {
		t.Fatalf("want 204 got %d", rec.Code)
	}
	rec = doJSON(t, h, "PUT", path, map[string]int64{"amount_minor": -1})
	if rec.Code != 400 {
		t.Fatalf("want 400 got %d", rec.Code)
	}
	rec = doJSON(t, h, "DELETE", path, nil)
	if rec.Code != 204 {
		t.Fatalf("want 204 got %d", rec.Code)
	}
}

func TestDashboardWithoutPeriod(t *testing.T) {
	_, h := newHandler(t)
	rec := doJSON(t, h, "GET", "/api/v1/dashboard", nil)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d", rec.Code)
	}
	var d struct {
		Period *domain.Period `json:"period"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if d.Period != nil {
		t.Fatalf("want no period, got %+v", d.Period)
	}
}
