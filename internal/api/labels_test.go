package api_test

import (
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
