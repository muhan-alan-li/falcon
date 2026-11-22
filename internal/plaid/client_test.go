package plaid

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestParsePlaidAmount(t *testing.T) {
	cases := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"12.34", -1234, true},
		{"12.345", 0, false},
		{"-10.00", 1000, true},
		{"0.00", 0, true},
		{"1.2", -120, true},
		{"1", -100, true},
		{"+5.50", -550, true},
		{"1.234", 0, false},
		{"", 0, false},
		{"abc", 0, false},
	}
	for _, c := range cases {
		got, err := ParsePlaidAmount(json.Number(c.in))
		if c.ok {
			if err != nil || got != c.want {
				t.Errorf(
					"ParsePlaidAmount(%q) = %d, %v; want %d",
					c.in,
					got,
					err,
					c.want,
				)
			}
			continue
		}
		if err == nil {
			t.Errorf("ParsePlaidAmount(%q) = %d; want error", c.in, got)
		}
	}
}

func TestHTTPClientHeadersBodyAndRetry(t *testing.T) {
	var calls int32
	var gotAuthID, gotAuthSecret, gotPath string
	var gotBody map[string]any

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		gotPath = r.URL.Path
		gotAuthID = r.Header.Get("PLAID-CLIENT-ID")
		gotAuthSecret = r.Header.Get("PLAID-SECRET")
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		if n == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error_type": "RATE_LIMIT_EXCEEDED", "error_code": "RATE_LIMIT_EXCEEDED", "error_message": "slow down",
			})
			return
		}
		_ = json.NewEncoder(w).
			Encode(map[string]any{"link_token": "link-sandbox-123", "expiration": "2026-11-17T00:00:00Z", "request_id": "req"})
	}))
	defer srv.Close()

	c := NewHTTPClientForBaseURL(
		srv.URL,
		"client-id",
		"secret",
		"https://example.test/webhook",
		"https://example.test/return",
	)
	c.SetHTTPClient(srv.Client())
	c.sleep = func(time.Duration) {}

	resp, err := c.CreateLinkToken(
		context.Background(),
		LinkTokenRequest{ClientUserID: "budget-user-42"},
	)
	if err != nil {
		t.Fatalf("CreateLinkToken: %v", err)
	}
	if resp.LinkToken != "link-sandbox-123" {
		t.Fatalf("link token = %q", resp.LinkToken)
	}
	if atomic.LoadInt32(&calls) != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
	if gotPath != "/link/token/create" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotAuthID != "client-id" || gotAuthSecret != "secret" {
		t.Fatalf("headers id=%q secret=%q", gotAuthID, gotAuthSecret)
	}
	if gotBody["client_name"] != "Budget" || gotBody["language"] != "en" {
		t.Fatalf("body = %#v", gotBody)
	}
	user, _ := gotBody["user"].(map[string]any)
	if user["client_user_id"] != "budget-user-42" {
		t.Fatalf("user = %#v", gotBody["user"])
	}
	if _, ok := gotBody["client_user_id"]; ok {
		t.Fatalf("client_user_id must be nested under user: %#v", gotBody)
	}
	products, _ := gotBody["products"].([]any)
	if len(products) != 1 || products[0] != "transactions" {
		t.Fatalf("products = %#v", gotBody["products"])
	}
	countries, _ := gotBody["country_codes"].([]any)
	if len(countries) != 1 || countries[0] != "CA" {
		t.Fatalf("country_codes = %#v", gotBody["country_codes"])
	}
	tx, _ := gotBody["transactions"].(map[string]any)
	if tx["days_requested"] != float64(90) {
		t.Fatalf("transactions = %#v", gotBody["transactions"])
	}
	if gotBody["webhook"] != "https://example.test/webhook" {
		t.Fatalf("webhook = %#v", gotBody["webhook"])
	}
	if gotBody["redirect_uri"] != "https://example.test/return" {
		t.Fatalf("redirect_uri = %#v", gotBody["redirect_uri"])
	}
}

func TestHTTPClientUpdateLinkTokenBody(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		_ = json.NewEncoder(w).
			Encode(map[string]any{"link_token": "link-update", "expiration": "2026-11-17T00:00:00Z", "request_id": "req"})
	}))
	defer srv.Close()

	c := NewHTTPClientForBaseURL(srv.URL, "id", "secret", "", "https://example.test/return")
	c.SetHTTPClient(srv.Client())
	if _, err := c.CreateUpdateLinkToken(
		context.Background(),
		"access-token",
		"budget-user-42",
	); err != nil {
		t.Fatalf("CreateUpdateLinkToken: %v", err)
	}
	if gotBody["access_token"] != "access-token" {
		t.Fatalf("access_token = %#v", gotBody["access_token"])
	}
	if gotBody["redirect_uri"] != "https://example.test/return" {
		t.Fatalf("redirect_uri = %#v", gotBody["redirect_uri"])
	}
	if gotBody["client_name"] != "Budget" || gotBody["language"] != "en" {
		t.Fatalf(
			"client_name = %#v language = %#v",
			gotBody["client_name"],
			gotBody["language"],
		)
	}
	countries, _ := gotBody["country_codes"].([]any)
	if len(countries) != 1 || countries[0] != "CA" {
		t.Fatalf("country_codes = %#v", gotBody["country_codes"])
	}
	user, _ := gotBody["user"].(map[string]any)
	if user["client_user_id"] != "budget-user-42" {
		t.Fatalf("user = %#v", gotBody["user"])
	}
	if _, ok := gotBody["products"]; ok {
		t.Fatalf("products must not be set: %#v", gotBody["products"])
	}
	if _, ok := gotBody["transactions"]; ok {
		t.Fatalf("transactions must not be set: %#v", gotBody["transactions"])
	}
}

func TestHTTPClientSyncOptions(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"added": []any{}, "modified": []any{}, "removed": []any{},
			"next_cursor": "next", "has_more": false, "request_id": "req",
		})
	}))
	defer srv.Close()

	c := NewHTTPClientForBaseURL(srv.URL, "id", "secret", "", "")
	c.SetHTTPClient(srv.Client())
	_, err := c.SyncTransactions(context.Background(), "access-token", "cur", 500, true)
	if err != nil {
		t.Fatalf("SyncTransactions: %v", err)
	}
	opts, _ := gotBody["options"].(map[string]any)
	if opts["include_original_description"] != true {
		t.Fatalf("options = %#v", gotBody["options"])
	}
	if gotBody["cursor"] != "cur" || gotBody["count"] != float64(500) {
		t.Fatalf("body = %#v", gotBody)
	}
}

// TestHTTPClientRetriesReadOnServerError proves that a read repeats after a
// 5xx error.
func TestHTTPClientRetriesReadOnServerError(t *testing.T) {
	var calls int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte("bad gateway"))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"added": []any{}, "modified": []any{}, "removed": []any{},
			"next_cursor": "next", "has_more": false, "request_id": "r",
		})
	}))
	defer srv.Close()

	c := NewHTTPClientForBaseURL(srv.URL, "id", "secret", "", "")
	c.SetHTTPClient(srv.Client())
	c.sleep = func(time.Duration) {}
	if _, err := c.SyncTransactions(context.Background(), "access-token", "cur", 100, false); err != nil {
		t.Fatalf("SyncTransactions: %v", err)
	}
	if atomic.LoadInt32(&calls) != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
}

// TestHTTPClientDoesNotRetryWriteOnServerError proves that a 5xx error on a
// write is not repeated. The server may have run the request.
func TestHTTPClientDoesNotRetryWriteOnServerError(t *testing.T) {
	var calls int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("bad gateway"))
	}))
	defer srv.Close()

	c := NewHTTPClientForBaseURL(srv.URL, "id", "secret", "", "")
	c.SetHTTPClient(srv.Client())
	c.sleep = func(time.Duration) {}
	if _, err := c.ExchangePublicToken(context.Background(), "public"); err == nil {
		t.Fatal("want an error")
	}
	if atomic.LoadInt32(&calls) != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}

// TestBackoffDelayIsCapped proves that one Retry-After value cannot hold a
// request open for an hour.
func TestBackoffDelayIsCapped(t *testing.T) {
	if got := backoffDelay(0, "3600"); got != maxRetryDelay {
		t.Fatalf("backoffDelay = %v, want %v", got, maxRetryDelay)
	}
	if got := backoffDelay(0, "2"); got != 2*time.Second {
		t.Fatalf("backoffDelay = %v, want 2s", got)
	}
}
