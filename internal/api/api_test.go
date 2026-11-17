package api_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/muhan-alan-li/falcon/internal/api"
	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/domain"
)

const testSeed = `
INSERT INTO users (id, name, created_at) VALUES
    (1, 'Alex', '2026-01-01T00:00:00Z'),
    (2, 'Sam', '2026-01-01T00:00:00Z');
INSERT INTO user_emails (email, user_id, created_at) VALUES
    ('alex.work@example.com', 1, '2026-01-01T00:00:00Z'),
    ('alex.other@example.com', 1, '2026-01-01T00:00:00Z'),
    ('sam@example.com', 2, '2026-01-01T00:00:00Z');
INSERT INTO spaces (id, kind, name, created_at) VALUES
    (1, 'personal', 'Alex', '2026-01-01T00:00:00Z'),
    (2, 'personal', 'Sam', '2026-01-01T00:00:00Z'),
    (3, 'shared', 'Shared', '2026-01-01T00:00:00Z');
INSERT INTO space_members (space_id, user_id) VALUES
    (1, 1), (3, 1), (2, 2), (3, 2);
`

const testEmail = "alex.work@example.com"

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
	if err := st.ApplyScript(context.Background(), testSeed); err != nil {
		t.Fatal(err)
	}
	return st, api.New(st, api.Options{DevUserEmail: testEmail})
}

// testSpaceID returns the personal space of the test user.
func testSpaceID(t *testing.T, st *db.Store) int64 {
	t.Helper()
	user, err := st.UserByEmail(context.Background(), testEmail)
	if err != nil {
		t.Fatal(err)
	}
	space, err := st.PersonalSpace(context.Background(), user.ID)
	if err != nil {
		t.Fatal(err)
	}
	return space.ID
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

const wealthsimpleHeader = "transaction_date,transaction_time,account_number,account_type,transaction_type,transaction_sub_type,status,payee,payee_email,amount,currency,notes\n"

func wealthsimpleCSV(rows ...string) []byte {
	var b strings.Builder
	b.WriteString(wealthsimpleHeader)
	for _, row := range rows {
		b.WriteString(row)
		b.WriteString("\n")
	}
	return []byte(b.String())
}

func doUpload(t *testing.T, h http.Handler, fields map[string]string, fileName string, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for key, value := range fields {
		if err := mw.WriteField(key, value); err != nil {
			t.Fatal(err)
		}
	}
	fw, err := mw.CreateFormFile("file", fileName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/v1/imports", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error: %v body=%s", err, rec.Body.String())
	}
	return body.Error.Code
}

func errorMessage(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error: %v body=%s", err, rec.Body.String())
	}
	return body.Error.Message
}

func mustAccount(t *testing.T, st *db.Store, name string) domain.Account {
	t.Helper()
	return mustAccountFormat(t, st, name, domain.FormatAmexCA)
}

func mustAccountFormat(t *testing.T, st *db.Store, name, format string) domain.Account {
	t.Helper()
	a, err := st.CreateAccount(context.Background(), domain.Account{
		SpaceID: testSpaceID(t, st),
		Name:    name, Type: domain.AccountCreditCard, Currency: "CAD",
		Format: format,
	})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func mustLabel(t *testing.T, st *db.Store, name string) domain.Label {
	t.Helper()
	l, err := st.CreateLabel(context.Background(), testSpaceID(t, st), name)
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
	if acct.Name != "Amex" || acct.ID == 0 || acct.Format != domain.FormatAmexCA {
		t.Fatalf("bad account: %+v", acct)
	}
	rec = doJSON(t, h, "POST", "/api/v1/accounts", map[string]any{
		"name": "Amex", "type": "credit_card", "currency": "CAD", "format": "amex_ca",
	})
	if rec.Code != 409 {
		t.Fatalf("want 409 got %d: %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, "POST", "/api/v1/accounts", map[string]any{
		"name": "Bad", "type": "credit_card", "currency": "CAD", "format": "unknown",
	})
	if rec.Code != 400 {
		t.Fatalf("want 400 got %d: %s", rec.Code, rec.Body.String())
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

func TestPatchAccount(t *testing.T) {
	st, h := newHandler(t)
	cad := mustAccount(t, st, "Amex")
	usd, err := st.CreateAccount(context.Background(), domain.Account{
		SpaceID: cad.SpaceID,
		Name:    "US Visa", Type: domain.AccountCreditCard, Currency: "USD",
		Format: domain.FormatAmexCA,
	})
	if err != nil {
		t.Fatal(err)
	}
	tx := mustTx(t, st, domain.Transaction{AccountID: cad.ID, PostedOn: "2026-10-28", AmountMinor: -1000, Payee: "Store"})

	rec := doJSON(t, h, "PATCH", "/api/v1/transactions/"+itoa(tx.ID), map[string]any{"account_id": usd.ID})
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	got := decode[domain.Transaction](t, rec)
	if got.AccountID != usd.ID || got.AccountName != "US Visa" {
		t.Fatalf("account not changed: %+v", got)
	}
	if got.Currency != "USD" {
		t.Fatalf("currency not changed: %+v", got)
	}

	rec = doJSON(t, h, "PATCH", "/api/v1/transactions/"+itoa(tx.ID), map[string]any{"account_id": 9999})
	if rec.Code != 400 {
		t.Fatalf("want 400 got %d: %s", rec.Code, rec.Body.String())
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
	mustTx(t, st, domain.Transaction{
		AccountID: acct.ID, PostedOn: "2026-10-15", AmountMinor: -15000,
		Payee: "Grocer", LabelID: &food.ID,
	})

	rec := doJSON(t, h, "GET", "/api/v1/dashboard?month=2026-10", nil)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	var d domain.Dashboard
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if d.Month != "2026-10" || d.MoneyOut != 15000 || len(d.Categories) != 1 {
		t.Fatalf("unexpected dashboard: %+v", d)
	}
	if d.Categories[0].OverBudgetByMinor != 5000 || d.OverBudgetCount != 1 {
		t.Fatalf("unexpected budget status: %+v", d.Categories[0])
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

func TestDashboardDefaultsToLatestMonth(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccount(t, st, "Amex")
	mustTx(t, st, domain.Transaction{
		AccountID: acct.ID, PostedOn: "2026-08-15", AmountMinor: -1000, Payee: "Old",
	})
	mustTx(t, st, domain.Transaction{
		AccountID: acct.ID, PostedOn: "2026-10-15", AmountMinor: -2000, Payee: "New",
	})
	rec := doJSON(t, h, "GET", "/api/v1/dashboard", nil)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	var d domain.Dashboard
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if d.Month != "2026-10" || d.MoneyOut != 2000 {
		t.Fatalf("unexpected dashboard: %+v", d)
	}
}

func TestDashboardInvalidMonthAndAccount(t *testing.T) {
	_, h := newHandler(t)
	rec := doJSON(t, h, "GET", "/api/v1/dashboard?month=2026-13", nil)
	if rec.Code != 400 {
		t.Fatalf("want 400 got %d: %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, "GET", "/api/v1/dashboard?account_id=0", nil)
	if rec.Code != 400 {
		t.Fatalf("want 400 got %d: %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, "GET", "/api/v1/dashboard?account_id=abc", nil)
	if rec.Code != 400 {
		t.Fatalf("want 400 got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDashboardAccountFilter(t *testing.T) {
	st, h := newHandler(t)
	a1 := mustAccount(t, st, "Amex")
	a2, err := st.CreateAccount(context.Background(), domain.Account{SpaceID: a1.SpaceID, Name: "Visa", Type: domain.AccountCreditCard, Currency: "CAD", Format: domain.FormatAmexCA})
	if err != nil {
		t.Fatal(err)
	}
	mustTx(t, st, domain.Transaction{AccountID: a1.ID, PostedOn: "2026-10-01", AmountMinor: -1000, Payee: "A1"})
	mustTx(t, st, domain.Transaction{AccountID: a2.ID, PostedOn: "2026-10-02", AmountMinor: -2000, Payee: "A2"})
	rec := doJSON(t, h, "GET", "/api/v1/dashboard?month=2026-10&account_id="+strconv.FormatInt(a1.ID, 10), nil)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	var d domain.Dashboard
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if d.MoneyOut != 1000 || d.TransactionCount != 1 {
		t.Fatalf("unexpected dashboard: %+v", d)
	}
}

func TestListFormats(t *testing.T) {
	_, h := newHandler(t)
	rec := doJSON(t, h, "GET", "/api/v1/formats", nil)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Formats []struct {
			ID    string `json:"id"`
			Label string `json:"label"`
		} `json:"formats"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Formats) != 2 {
		t.Fatalf("want 2 formats, got %+v", out.Formats)
	}
	if out.Formats[0].ID != domain.FormatAmexCA || out.Formats[0].Label != "Amex Canada" {
		t.Fatalf("unexpected first format: %+v", out.Formats[0])
	}
	if out.Formats[1].ID != domain.FormatWealthsimpleCA || out.Formats[1].Label != "Wealthsimple Canada" {
		t.Fatalf("unexpected second format: %+v", out.Formats[1])
	}
}

func TestImportUpload(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccountFormat(t, st, "Chequing", domain.FormatWealthsimpleCA)
	data := wealthsimpleCSV(
		"2026-10-02,13:58:29,00000000,Chequing,Prepaid Card,Purchase,Completed,FAKE SHOP,,-12.34,CAD,note",
		"2026-10-03,09:00:00,00000000,Chequing,Deposit,E Transfer Funding,Completed,,friend@example.com,100.00,CAD,",
	)
	rec := doUpload(t, h, map[string]string{
		"account_id":   itoa(acct.ID),
		"period_start": "2026-10-01",
		"period_end":   "2026-10-31",
	}, "statement.csv", data)
	if rec.Code != 201 {
		t.Fatalf("want 201 got %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Import   domain.Import `json:"import"`
		RowCount int           `json:"row_count"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.RowCount != 2 || out.Import.RowCount != 2 {
		t.Fatalf("unexpected row count: %+v", out)
	}
	if out.Import.AccountID != acct.ID || out.Import.Format != domain.FormatWealthsimpleCA {
		t.Fatalf("unexpected import: %+v", out.Import)
	}
	if out.Import.FileName != "statement.csv" {
		t.Fatalf("file name = %q; want statement.csv", out.Import.FileName)
	}
	if out.Import.PeriodStart == nil || *out.Import.PeriodStart != "2026-10-01" {
		t.Fatalf("unexpected period start: %+v", out.Import.PeriodStart)
	}
	if out.Import.PeriodEnd == nil || *out.Import.PeriodEnd != "2026-10-31" {
		t.Fatalf("unexpected period end: %+v", out.Import.PeriodEnd)
	}

	rec = doJSON(t, h, "GET", "/api/v1/transactions", nil)
	page := decode[domain.TransactionPage](t, rec)
	if page.TotalCount != 2 {
		t.Fatalf("want 2 transactions, got %+v", page)
	}
}

func TestImportDuplicateHash(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccountFormat(t, st, "Chequing", domain.FormatWealthsimpleCA)
	data := wealthsimpleCSV(
		"2026-10-02,13:58:29,00000000,Chequing,Prepaid Card,Purchase,Completed,FAKE SHOP,,-12.34,CAD,",
	)
	fields := map[string]string{
		"account_id":   itoa(acct.ID),
		"period_start": "2026-10-01",
		"period_end":   "2026-10-31",
	}
	rec := doUpload(t, h, fields, "statement.csv", data)
	if rec.Code != 201 {
		t.Fatalf("want 201 got %d: %s", rec.Code, rec.Body.String())
	}
	rec = doUpload(t, h, fields, "statement.csv", data)
	if rec.Code != 409 {
		t.Fatalf("want 409 got %d: %s", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "duplicate_hash" {
		t.Fatalf("code = %q; want duplicate_hash", code)
	}
	msg := errorMessage(t, rec)
	for _, want := range []string{"statement.csv", "Chequing", "sha256"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("message does not contain %q: %s", want, msg)
		}
	}

	rec = doJSON(t, h, "GET", "/api/v1/transactions", nil)
	page := decode[domain.TransactionPage](t, rec)
	if page.TotalCount != 1 {
		t.Fatalf("want 1 transaction after refusal, got %+v", page)
	}
}

func TestImportBadPeriod(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccountFormat(t, st, "Chequing", domain.FormatWealthsimpleCA)
	data := wealthsimpleCSV(
		"2026-10-02,13:58:29,00000000,Chequing,Prepaid Card,Purchase,Completed,FAKE SHOP,,-12.34,CAD,",
	)
	cases := []map[string]string{
		{
			"account_id":   itoa(acct.ID),
			"period_start": "2026-10-31",
			"period_end":   "2026-10-01",
		},
		{
			"account_id":   itoa(acct.ID),
			"period_start": "2026-13-01",
			"period_end":   "2026-10-31",
		},
	}
	for _, fields := range cases {
		rec := doUpload(t, h, fields, "statement.csv", data)
		if rec.Code != 400 {
			t.Fatalf("want 400 got %d: %s", rec.Code, rec.Body.String())
		}
		if code := errorCode(t, rec); code != "validation_error" {
			t.Fatalf("code = %q; want validation_error", code)
		}
	}
}

func TestImportUnknownAccount(t *testing.T) {
	_, h := newHandler(t)
	data := wealthsimpleCSV(
		"2026-10-02,13:58:29,00000000,Chequing,Prepaid Card,Purchase,Completed,FAKE SHOP,,-12.34,CAD,",
	)
	rec := doUpload(t, h, map[string]string{
		"account_id":   "9999",
		"period_start": "2026-10-01",
		"period_end":   "2026-10-31",
	}, "statement.csv", data)
	if rec.Code != 400 {
		t.Fatalf("want 400 got %d: %s", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "validation_error" {
		t.Fatalf("code = %q; want validation_error", code)
	}
}

func TestImportParseFailure(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccountFormat(t, st, "Chequing", domain.FormatWealthsimpleCA)
	data := wealthsimpleCSV(
		"2026-10-02,13:58:29,00000000,Chequing,Prepaid Card,Purchase,Completed,FAKE SHOP,,bad,CAD,",
	)
	rec := doUpload(t, h, map[string]string{
		"account_id":   itoa(acct.ID),
		"period_start": "2026-10-01",
		"period_end":   "2026-10-31",
	}, "statement.csv", data)
	if rec.Code != 400 {
		t.Fatalf("want 400 got %d: %s", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "import_failed" {
		t.Fatalf("code = %q; want import_failed", code)
	}
	msg := errorMessage(t, rec)
	for _, want := range []string{"statement.csv", "line 2", "amount"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("message does not contain %q: %s", want, msg)
		}
	}
	rec = doJSON(t, h, "GET", "/api/v1/transactions", nil)
	page := decode[domain.TransactionPage](t, rec)
	if page.TotalCount != 0 {
		t.Fatalf("parse failure wrote rows: %+v", page)
	}
}

func TestImportOversize(t *testing.T) {
	_, h := newHandler(t)
	req := httptest.NewRequest("POST", "/api/v1/imports", strings.NewReader("x"))
	req.ContentLength = (64 << 20) + 1
	req.Header.Set("Content-Type", "multipart/form-data; boundary=test")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("want 413 got %d: %s", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "file_too_large" {
		t.Fatalf("code = %q; want file_too_large", code)
	}
}

func TestAuthMeReturnsUserAndSpaces(t *testing.T) {
	_, h := newHandler(t)
	rec := doJSON(t, h, "GET", "/api/v1/auth/me", nil)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	var session domain.Session
	if err := json.Unmarshal(rec.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	if session.User.Name != "Alex" || session.User.Email != testEmail {
		t.Fatalf("unexpected user: %+v", session.User)
	}
	if len(session.Spaces) != 2 {
		t.Fatalf("want 2 spaces, got %+v", session.Spaces)
	}
	if session.Spaces[0].Name != "Alex" || session.Spaces[0].Kind != domain.SpacePersonal {
		t.Fatalf("unexpected first space: %+v", session.Spaces[0])
	}
	if session.Spaces[1].Name != "Shared" || session.Spaces[1].Kind != domain.SpaceShared {
		t.Fatalf("unexpected second space: %+v", session.Spaces[1])
	}
}

func TestForeignSpaceReturnsNotFound(t *testing.T) {
	st, h := newHandler(t)
	sam, err := st.FindSpaceByName(context.Background(), "Sam")
	if err != nil {
		t.Fatal(err)
	}
	rec := doJSON(t, h, "GET", "/api/v1/accounts?space_id="+itoa(sam.ID), nil)
	if rec.Code != 404 {
		t.Fatalf("read: want 404 got %d: %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, "POST", "/api/v1/accounts", map[string]any{
		"space_id": sam.ID, "name": "Amex", "type": "credit_card",
		"currency": "CAD", "format": "amex_ca",
	})
	if rec.Code != 404 {
		t.Fatalf("create: want 404 got %d: %s", rec.Code, rec.Body.String())
	}
	samAccount, err := st.CreateAccount(context.Background(), domain.Account{
		SpaceID: sam.ID, Name: "Sam Amex", Type: domain.AccountCreditCard,
		Currency: "CAD", Format: domain.FormatAmexCA,
	})
	if err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, h, "GET", "/api/v1/dashboard?month=2026-10&account_id="+itoa(samAccount.ID), nil)
	if rec.Code != 404 {
		t.Fatalf("dashboard: want 404 got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestCrossSpaceLabelIsRejected(t *testing.T) {
	st, h := newHandler(t)
	rec := doJSON(t, h, "POST", "/api/v1/labels", map[string]any{"name": "Food"})
	if rec.Code != 201 {
		t.Fatalf("want 201 got %d: %s", rec.Code, rec.Body.String())
	}
	personalLabel := decode[domain.Label](t, rec)

	shared, err := st.FindSpaceByName(context.Background(), "Shared")
	if err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, h, "POST", "/api/v1/accounts", map[string]any{
		"space_id": shared.ID, "name": "House Amex", "type": "credit_card",
		"currency": "CAD", "format": "amex_ca",
	})
	if rec.Code != 201 {
		t.Fatalf("want 201 got %d: %s", rec.Code, rec.Body.String())
	}
	account := decode[domain.Account](t, rec)

	body := map[string]any{
		"account_id": account.ID, "posted_on": "2026-10-28",
		"amount_minor": -1000, "payee": "Store", "label_id": personalLabel.ID,
	}
	rec = doJSON(t, h, "POST", "/api/v1/transactions", body)
	if rec.Code != 400 {
		t.Fatalf("want 400 got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSharedSpaceHoldsItsOwnData(t *testing.T) {
	st, h := newHandler(t)
	shared, err := st.FindSpaceByName(context.Background(), "Shared")
	if err != nil {
		t.Fatal(err)
	}
	rec := doJSON(t, h, "POST", "/api/v1/accounts", map[string]any{
		"space_id": shared.ID, "name": "House Amex", "type": "credit_card",
		"currency": "CAD", "format": "amex_ca",
	})
	if rec.Code != 201 {
		t.Fatalf("want 201 got %d: %s", rec.Code, rec.Body.String())
	}
	acct := decode[domain.Account](t, rec)
	if acct.SpaceID != shared.ID {
		t.Fatalf("unexpected space: %+v", acct)
	}
	rec = doJSON(t, h, "POST", "/api/v1/transactions", map[string]any{
		"account_id": acct.ID, "posted_on": "2026-10-28", "amount_minor": -1000,
		"payee": "Store",
	})
	if rec.Code != 201 {
		t.Fatalf("want 201 got %d: %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, h, "GET", "/api/v1/accounts", nil)
	if got := decode[struct {
		Accounts []domain.Account `json:"accounts"`
	}](t, rec); len(got.Accounts) != 0 {
		t.Fatalf("personal space must stay empty: %+v", got.Accounts)
	}
	rec = doJSON(t, h, "GET", "/api/v1/transactions", nil)
	if got := decode[domain.TransactionPage](t, rec); got.TotalCount != 0 {
		t.Fatalf("personal transactions must stay empty: %+v", got)
	}
	rec = doJSON(t, h, "GET", "/api/v1/transactions?space_id="+itoa(shared.ID), nil)
	if got := decode[domain.TransactionPage](t, rec); got.TotalCount != 1 {
		t.Fatalf("shared transactions: want 1, got %+v", got)
	}
}
