package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/muhan-alan-li/falcon/internal/httpx"
)

func TestSameOriginGuardExemptWebhook(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := httpx.SameOriginGuardExempt(next, http.MethodPost, "/api/v1/plaid/webhook")

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/plaid/webhook",
		strings.NewReader("{}"),
	)
	req.Header.Set("Origin", "https://other.example")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("webhook want 200 got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/transactions", strings.NewReader("{}"))
	req.Header.Set("Origin", "https://other.example")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("other route want 403 got %d", rec.Code)
	}
}
