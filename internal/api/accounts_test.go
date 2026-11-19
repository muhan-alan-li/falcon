package api_test

import (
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
