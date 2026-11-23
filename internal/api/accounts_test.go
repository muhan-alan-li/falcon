package api_test

import (
	"context"
	"testing"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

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

func TestRenameAccount(t *testing.T) {
	st, h := newHandler(t)
	ctx := context.Background()
	acct, err := st.CreateAccount(ctx, domain.Account{
		UserID: testUserID(t, st), Name: "Amex", Type: domain.AccountCreditCard,
		Currency: "CAD", Format: domain.FormatAmexCA,
	})
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/accounts/" + itoa(acct.ID)
	rec := doJSON(t, h, "PATCH", path, map[string]any{"name": "  Amex Gold  "})
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	got := decode[domain.Account](t, rec)
	if got.Name != "Amex Gold" {
		t.Fatalf("want Amex Gold got %q", got.Name)
	}

	sam, err := st.FindUserByName(ctx, "Sam")
	if err != nil {
		t.Fatal(err)
	}
	samAcct, err := st.CreateAccount(ctx, domain.Account{
		UserID: sam.ID, Name: "Sam Amex", Type: domain.AccountCreditCard,
		Currency: "CAD", Format: domain.FormatAmexCA,
	})
	if err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, h, "PATCH", "/api/v1/accounts/"+itoa(samAcct.ID), map[string]any{
		"name": "Stolen",
	})
	if rec.Code != 403 {
		t.Fatalf("foreign account: want 403 got %d: %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, "PATCH", path, map[string]any{"name": " "})
	if rec.Code != 400 {
		t.Fatalf("blank name: want 400 got %d: %s", rec.Code, rec.Body.String())
	}
}
