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

func TestRootRedirects(t *testing.T) {
	f := newFixture(t)
	rec := f.get(t, "/")
	if rec.Code != http.StatusFound {
		t.Fatalf("want 302, got %d", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/transactions" {
		t.Fatalf("want /transactions, got %q", loc)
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
