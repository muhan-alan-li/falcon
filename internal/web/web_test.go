package web_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/domain"
	"github.com/muhan-alan-li/falcon/internal/web"
)

type fixture struct {
	handler http.Handler
	store   *db.Store
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	st, err := db.Open(filepath.Join(t.TempDir(), "budget.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return fixture{handler: web.New(st), store: st}
}

func (f fixture) account(t *testing.T, name string) domain.Account {
	t.Helper()
	a, err := f.store.CreateAccount(context.Background(), domain.Account{
		Name: name, Type: domain.AccountCreditCard, Currency: "CAD",
		Format: domain.FormatAmexCA,
	})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func (f fixture) transaction(t *testing.T, accountID int64, payee, postedOn string, labelID *int64) domain.Transaction {
	t.Helper()
	tx, err := f.store.CreateTransaction(context.Background(), domain.Transaction{
		AccountID: accountID, PostedOn: postedOn, AmountMinor: -1234,
		Payee: payee, LabelID: labelID,
	})
	if err != nil {
		t.Fatal(err)
	}
	return tx
}

func (f fixture) label(t *testing.T, name string) domain.Label {
	t.Helper()
	l, err := f.store.CreateLabel(context.Background(), name)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func (f fixture) get(t *testing.T, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func (f fixture) post(t *testing.T, target string, values url.Values, htmx bool) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if htmx {
		req.Header.Set("HX-Request", "true")
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

func TestRootDashboard(t *testing.T) {
	f := newFixture(t)
	rec := f.get(t, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Overview") {
		t.Fatalf("dashboard not found in body")
	}
	if !strings.Contains(rec.Body.String(), "No completed statement period") {
		t.Fatalf("empty period state not found")
	}
}

func TestTransactionsPageShowsPayee(t *testing.T) {
	f := newFixture(t)
	a := f.account(t, "Amex")
	f.transaction(t, a.ID, "EXAMPLE COFFEE SHOP", "2026-10-28", nil)
	rec := f.get(t, "/transactions")
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "EXAMPLE COFFEE SHOP") {
		t.Fatalf("payee not found in body")
	}
}

func TestTransactionRowsIsPartial(t *testing.T) {
	f := newFixture(t)
	a := f.account(t, "Amex")
	f.transaction(t, a.ID, "Store", "2026-10-28", nil)
	rec := f.get(t, "/transactions/rows")
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "<html") {
		t.Fatalf("partial contains <html>: %s", body)
	}
	if !strings.Contains(body, "table-region") {
		t.Fatalf("partial missing table region: %s", body)
	}
}

func TestCreateLabelByForm(t *testing.T) {
	f := newFixture(t)
	rec := f.post(t, "/labels", url.Values{"name": {"Food"}}, false)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("want 303, got %d: %s", rec.Code, rec.Body.String())
	}
	rec = f.get(t, "/labels")
	if !strings.Contains(rec.Body.String(), "Food") {
		t.Fatalf("label not listed")
	}
}

func TestCreateAccountByForm(t *testing.T) {
	f := newFixture(t)
	rec := f.post(t, "/accounts", url.Values{
		"name":     {"Amex"},
		"type":     {"credit_card"},
		"currency": {"CAD"},
	}, false)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("want 303, got %d: %s", rec.Code, rec.Body.String())
	}
	rec = f.get(t, "/accounts")
	if !strings.Contains(rec.Body.String(), "Amex") {
		t.Fatalf("account not listed")
	}
}

func TestSetLabelReturnsRowPartial(t *testing.T) {
	f := newFixture(t)
	a := f.account(t, "Amex")
	l := f.label(t, "Food")
	tx := f.transaction(t, a.ID, "Store", "2026-10-28", nil)
	rec := f.post(t, "/transactions/"+strconv.FormatInt(tx.ID, 10)+"/label",
		url.Values{"label_id": {strconv.FormatInt(l.ID, 10)}}, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, "<html") {
		t.Fatalf("row partial contains <html>: %s", body)
	}
	if !strings.Contains(body, "Food") {
		t.Fatalf("label not found in row: %s", body)
	}
	if !strings.Contains(body, "<tr") {
		t.Fatalf("row partial missing tr: %s", body)
	}
}

func TestReportsShowLabelName(t *testing.T) {
	f := newFixture(t)
	a := f.account(t, "Amex")
	l := f.label(t, "Food")
	f.transaction(t, a.ID, "Store", "2026-10-05", &l.ID)
	rec := f.get(t, "/reports?month=2026-10")
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Food") {
		t.Fatalf("label name not found in report")
	}
}

func TestDashboardWithCompletedPeriodAndBudgets(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.account(t, "Amex")
	food := f.label(t, "Food")
	if _, err := f.store.SetBudget(ctx, food.ID, 10000); err != nil {
		t.Fatal(err)
	}
	end := time.Now().AddDate(0, 0, -1).Format(domain.DateLayout)
	start := end
	if _, err := f.store.CreateImport(ctx, domain.Import{
		AccountID:   a.ID,
		FileName:    "period.csv",
		StoredPath:  "imports/period.csv",
		SHA256:      "period-fixture",
		PeriodStart: &start,
		PeriodEnd:   &end,
		ImportedAt:  time.Now().UTC(),
	}, nil); err != nil {
		t.Fatal(err)
	}
	tx, err := f.store.CreateTransaction(ctx, domain.Transaction{
		AccountID: a.ID, PostedOn: end, AmountMinor: -15000,
		Payee: "Grocer", LabelID: &food.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = tx
	oldEnd := time.Now().AddDate(0, -2, 0).Format(domain.DateLayout)
	oldStart := oldEnd
	if _, err := f.store.CreateImport(ctx, domain.Import{
		AccountID:   a.ID,
		FileName:    "old.csv",
		StoredPath:  "imports/old.csv",
		SHA256:      "old-period-fixture",
		PeriodStart: &oldStart,
		PeriodEnd:   &oldEnd,
		ImportedAt:  time.Now().UTC(),
	}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.CreateTransaction(ctx, domain.Transaction{
		AccountID: a.ID, PostedOn: oldEnd, AmountMinor: -777,
		Payee: "Old Store", LabelID: &food.ID,
	}); err != nil {
		t.Fatal(err)
	}
	rec := f.get(t, "/dashboard")
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", rec.Code, body)
	}
	for _, want := range []string{"Latest completed statement", "Expenses by label", "Food", "Over by", "Merchants"} {
		if !strings.Contains(body, want) {
			t.Fatalf("dashboard missing %q", want)
		}
	}
	rec = f.get(t, "/budgets")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Monthly budget") {
		t.Fatalf("budgets page failed: %d", rec.Code)
	}
	rec = f.post(t, "/budgets", url.Values{
		"budget_" + strconv.FormatInt(food.ID, 10): {"250.00"},
	}, false)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("want 303, got %d: %s", rec.Code, rec.Body.String())
	}
	rec = f.get(t, "/budgets")
	if !strings.Contains(rec.Body.String(), "250.00") {
		t.Fatalf("saved budget not found")
	}

	rec = f.get(t, "/dashboard?period="+url.QueryEscape(oldStart+"|"+oldEnd))
	if rec.Code != http.StatusOK {
		t.Fatalf("selected period failed: %d", rec.Code)
	}
	body = rec.Body.String()
	if !strings.Contains(body, "Selected statement period") {
		t.Fatalf("selected period label not found")
	}
	if !strings.Contains(body, "7.77") {
		t.Fatalf("selected period data not found")
	}
}

func TestBudgetSaveHTMXReturnsPartial(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.account(t, "Amex")
	food := f.label(t, "Food")
	end := time.Now().AddDate(0, 0, -1).Format(domain.DateLayout)
	start := end
	if _, err := f.store.CreateImport(ctx, domain.Import{
		AccountID:   a.ID,
		FileName:    "htmx-period.csv",
		StoredPath:  "imports/htmx-period.csv",
		SHA256:      "htmx-period-fixture",
		PeriodStart: &start,
		PeriodEnd:   &end,
		ImportedAt:  time.Now().UTC(),
	}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.CreateTransaction(ctx, domain.Transaction{
		AccountID: a.ID, PostedOn: end, AmountMinor: -15000,
		Payee: "Grocer", LabelID: &food.ID,
	}); err != nil {
		t.Fatal(err)
	}
	rec := f.post(t, "/budgets", url.Values{
		"budget_" + strconv.FormatInt(food.ID, 10): {"120.00"},
	}, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, "<html") {
		t.Fatalf("HTMX response must be a partial")
	}
	for _, want := range []string{"budget-form", "Saved.", "120.00", "Spent", "meter-fill"} {
		if !strings.Contains(body, want) {
			t.Fatalf("partial missing %q: %s", want, body)
		}
	}
	if strings.Contains(body, "ZgotmplZ") {
		t.Fatalf("bar width was sanitized: %s", body)
	}
}

func TestPageAssetsAreVersionedAndFresh(t *testing.T) {
	f := newFixture(t)
	rec := f.get(t, "/transactions")
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "/static/app.css?v=") {
		t.Fatalf("CSS URL is not versioned: %s", body[:200])
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("want no-store, got %q", got)
	}
}
