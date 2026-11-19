package api_test

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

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

	mustTx(
		t,
		st,
		domain.Transaction{
			AccountID:   acct.ID,
			PostedOn:    "2026-10-01",
			AmountMinor: -1000,
			Payee:       "Coffee",
			LabelID:     &food.ID,
		},
	)
	mustTx(
		t,
		st,
		domain.Transaction{
			AccountID:   acct.ID,
			PostedOn:    "2026-10-15",
			AmountMinor: -2000,
			Payee:       "Lunch",
			Excluded:    true,
		},
	)
	mustTx(
		t,
		st,
		domain.Transaction{
			AccountID:   acct.ID,
			PostedOn:    "2026-11-01",
			AmountMinor: -300,
			Payee:       "Tea",
		},
	)
	mustTx(
		t,
		st,
		domain.Transaction{
			AccountID:   other.ID,
			PostedOn:    "2026-10-10",
			AmountMinor: -500,
			Payee:       "Other",
		},
	)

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

func TestPatchReviewedAndFilter(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccount(t, st, "Amex")
	tx := mustTx(
		t,
		st,
		domain.Transaction{
			AccountID:   acct.ID,
			PostedOn:    "2026-10-28",
			AmountMinor: -1000,
			Payee:       "Store",
		},
	)

	rec := doJSON(t, h, "GET", "/api/v1/transactions?reviewed=0", nil)
	page := decode[domain.TransactionPage](t, rec)
	if page.TotalCount != 1 || page.Transactions[0].Reviewed {
		t.Fatalf("unreviewed rows: %+v", page)
	}

	rec = doJSON(
		t,
		h,
		"PATCH",
		"/api/v1/transactions/"+itoa(tx.ID),
		map[string]any{"reviewed": true},
	)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	got := decode[domain.Transaction](t, rec)
	if !got.Reviewed {
		t.Fatalf("reviewed not set: %+v", got)
	}

	rec = doJSON(t, h, "GET", "/api/v1/transactions?reviewed=0", nil)
	page = decode[domain.TransactionPage](t, rec)
	if page.TotalCount != 0 {
		t.Fatalf("unreviewed rows after patch: %+v", page)
	}
	rec = doJSON(t, h, "GET", "/api/v1/transactions?reviewed=1", nil)
	page = decode[domain.TransactionPage](t, rec)
	if page.TotalCount != 1 || !page.Transactions[0].Reviewed {
		t.Fatalf("reviewed rows after patch: %+v", page)
	}
}

func TestPatchSetAndClearLabel(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccount(t, st, "Amex")
	food := mustLabel(t, st, "Food")
	tx := mustTx(
		t,
		st,
		domain.Transaction{
			AccountID:   acct.ID,
			PostedOn:    "2026-10-28",
			AmountMinor: -1000,
			Payee:       "Store",
		},
	)

	rec := doJSON(
		t,
		h,
		"PATCH",
		"/api/v1/transactions/"+itoa(tx.ID),
		map[string]any{"label_id": food.ID},
	)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	got := decode[domain.Transaction](t, rec)
	if got.LabelID == nil || *got.LabelID != food.ID {
		t.Fatalf("label not set: %+v", got)
	}

	rec = doJSON(
		t,
		h,
		"PATCH",
		"/api/v1/transactions/"+itoa(tx.ID),
		map[string]any{"label_id": nil},
	)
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
		UserID: cad.UserID,
		Name:   "US Visa", Type: domain.AccountCreditCard, Currency: "USD",
		Format: domain.FormatAmexCA,
	})
	if err != nil {
		t.Fatal(err)
	}
	tx := mustTx(
		t,
		st,
		domain.Transaction{
			AccountID:   cad.ID,
			PostedOn:    "2026-10-28",
			AmountMinor: -1000,
			Payee:       "Store",
		},
	)

	rec := doJSON(
		t,
		h,
		"PATCH",
		"/api/v1/transactions/"+itoa(tx.ID),
		map[string]any{"account_id": usd.ID},
	)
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

	rec = doJSON(
		t,
		h,
		"PATCH",
		"/api/v1/transactions/"+itoa(tx.ID),
		map[string]any{"account_id": 9999},
	)
	if rec.Code != 400 {
		t.Fatalf("want 400 got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDeleteHidesTransaction(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccount(t, st, "Amex")
	tx := mustTx(
		t,
		st,
		domain.Transaction{
			AccountID:   acct.ID,
			PostedOn:    "2026-10-28",
			AmountMinor: -1000,
			Payee:       "Store",
		},
	)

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
	tx1 := mustTx(
		t,
		st,
		domain.Transaction{
			AccountID:   acct.ID,
			PostedOn:    "2026-10-28",
			AmountMinor: -1000,
			Payee:       "A",
		},
	)
	tx2 := mustTx(
		t,
		st,
		domain.Transaction{
			AccountID:   acct.ID,
			PostedOn:    "2026-10-28",
			AmountMinor: -1000,
			Payee:       "B",
		},
	)
	rec := doJSON(
		t,
		h,
		"POST",
		"/api/v1/transactions/bulk-delete",
		map[string]any{"ids": []int64{tx1.ID, tx2.ID}},
	)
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
	mustTx(
		t,
		st,
		domain.Transaction{
			AccountID:   acct.ID,
			PostedOn:    "2026-10-28",
			AmountMinor: -1234,
			Payee:       "Store",
		},
	)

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

func TestExportCSVDefusesFormulas(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccount(t, st, "Amex")
	mustTx(t, st, domain.Transaction{
		AccountID: acct.ID, PostedOn: "2026-10-28", AmountMinor: -1234,
		Payee: "=cmd|' /C calc'!A0", Memo: "@SUM(A1)",
	})

	rec := doJSON(t, h, "GET", "/api/v1/transactions/export.csv", nil)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	rows, err := csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("want header+1 row got %d", len(rows))
	}
	if got := rows[1][7]; got != `'=cmd|' /C calc'!A0` {
		t.Fatalf("payee = %q, want a leading apostrophe", got)
	}
	if got := rows[1][8]; got != "'@SUM(A1)" {
		t.Fatalf("memo = %q, want a leading apostrophe", got)
	}
	// The amount keeps its minus sign, because it is a number and not text.
	if got := rows[1][5]; got != "-12.34" {
		t.Fatalf("amount = %q, want -12.34", got)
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
