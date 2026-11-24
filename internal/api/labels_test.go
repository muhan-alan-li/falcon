package api_test

import (
	"strings"
	"testing"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

func TestLabelCRUDAndDeleteClearsTransaction(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccount(t, st, "Amex")

	rec := doJSON(t, h, "POST", "/api/v1/labels", map[string]any{"name": "Food"})
	if rec.Code != 201 {
		t.Fatalf("want 201 got %d: %s", rec.Code, rec.Body.String())
	}
	label := decode[domain.Label](t, rec)

	rec = doJSON(
		t,
		h,
		"PATCH",
		"/api/v1/labels/"+itoa(label.ID),
		map[string]any{"name": "Groceries"},
	)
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

func TestIncomeLabelsAndDirectionFilter(t *testing.T) {
	st, h := newHandler(t)
	acct := mustAccount(t, st, "Chequing")

	rec := doJSON(t, h, "POST", "/api/v1/labels", map[string]any{
		"name": "Salary", "kind": "in",
	})
	if rec.Code != 201 {
		t.Fatalf("want 201 got %d: %s", rec.Code, rec.Body.String())
	}
	label := decode[domain.Label](t, rec)
	if label.Kind != domain.LabelKindIn {
		t.Fatalf("want income kind, got %q", label.Kind)
	}

	rec = doJSON(t, h, "POST", "/api/v1/labels", map[string]any{
		"name": "Wrong", "kind": "sideways",
	})
	if rec.Code != 400 {
		t.Fatalf("want 400 got %d: %s", rec.Code, rec.Body.String())
	}

	mustTx(t, st, domain.Transaction{
		AccountID: acct.ID, PostedOn: "2026-10-01", AmountMinor: 5000, Payee: "Pay",
	})
	mustTx(t, st, domain.Transaction{
		AccountID: acct.ID, PostedOn: "2026-10-02", AmountMinor: -300, Payee: "Buy",
	})

	rec = doJSON(t, h, "GET", "/api/v1/transactions?direction=in", nil)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	page := decode[domain.TransactionPage](t, rec)
	if page.TotalCount != 1 || page.Transactions[0].Payee != "Pay" {
		t.Fatalf("unexpected direction result: %+v", page.Transactions)
	}

	rec = doJSON(t, h, "GET", "/api/v1/transactions?direction=sideways", nil)
	if rec.Code != 400 || !strings.Contains(errorMessage(t, rec), "direction") {
		t.Fatalf("want direction error, got %d: %s", rec.Code, rec.Body.String())
	}
}
