package access

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// testKeys holds one RSA key pair and its JWK document for the test server.
type testKeys struct {
	key    *rsa.PublicKey
	priv   *rsa.PrivateKey
	jwkDoc []byte
}

func newTestKeys(t *testing.T, kid string) *testKeys {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pub := &priv.PublicKey
	doc, err := json.Marshal(map[string]any{
		"keys": []map[string]any{{
			"kty": "RSA",
			"kid": kid,
			"n":   base64RawURL(pub.N.Bytes()),
			"e":   base64RawURL(bigEndian(pub.E)),
			"alg": "RS256",
			"use": "sig",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return &testKeys{key: pub, priv: priv, jwkDoc: doc}
}

func newVerifier(t *testing.T, keys *testKeys) *Verifier {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(keys.jwkDoc)
	}))
	t.Cleanup(srv.Close)
	v := NewVerifier("example.cloudflareaccess.com", "test-aud")
	v.certBaseURL = srv.URL
	return v
}

func mint(t *testing.T, keys *testKeys, kid string, mod func(*jwt.MapClaims)) string {
	t.Helper()
	now := time.Now()
	c := jwt.MapClaims{
		"aud":   "test-aud",
		"exp":   now.Add(time.Hour).Unix(),
		"iat":   now.Unix(),
		"iss":   "https://example.cloudflareaccess.com",
		"sub":   "someone@example.com",
		"email": "someone@example.com",
	}
	if mod != nil {
		mod(&c)
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, c)
	token.Header["kid"] = kid
	raw, err := token.SignedString(keys.priv)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestVerifyAcceptsValidToken(t *testing.T) {
	keys := newTestKeys(t, "kid-1")
	v := newVerifier(t, keys)
	id, err := v.Verify(mint(t, keys, "kid-1", nil))
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if id.Email != "someone@example.com" {
		t.Errorf("email = %q, want %q", id.Email, "someone@example.com")
	}
}

func TestVerifyRejectsWrongAudience(t *testing.T) {
	keys := newTestKeys(t, "kid-1")
	v := newVerifier(t, keys)
	raw := mint(t, keys, "kid-1", func(c *jwt.MapClaims) { (*c)["aud"] = "other-aud" })
	if _, err := v.Verify(raw); err == nil {
		t.Fatal("want error for wrong audience")
	}
}

func TestVerifyRejectsExpiredToken(t *testing.T) {
	keys := newTestKeys(t, "kid-1")
	v := newVerifier(t, keys)
	raw := mint(
		t,
		keys,
		"kid-1",
		func(c *jwt.MapClaims) { (*c)["exp"] = time.Now().Add(-time.Hour).Unix() },
	)
	if _, err := v.Verify(raw); err == nil {
		t.Fatal("want error for expired token")
	}
}

func TestVerifyRejectsTamperedToken(t *testing.T) {
	keys := newTestKeys(t, "kid-1")
	v := newVerifier(t, keys)
	raw := mint(t, keys, "kid-1", nil)
	parts := strings.Split(raw, ".")
	parts[2] = parts[2] + "x"
	if _, err := v.Verify(strings.Join(parts, ".")); err == nil {
		t.Fatal("want error for tampered signature")
	}
}

func TestVerifyRefreshesKeysOnRotation(t *testing.T) {
	keys := newTestKeys(t, "kid-1")
	v := newVerifier(t, keys)
	clock := time.Now()
	v.now = func() time.Time { return clock }
	if _, err := v.Verify(mint(t, keys, "kid-1", nil)); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	// Cloudflare rotated the keys. The server serves only the new key.
	next := newTestKeys(t, "kid-2")
	v.certBaseURL = newCertServer(t, next)
	// The cooldown must pass before the verifier fetches keys again.
	clock = clock.Add(keyRefreshInterval + time.Second)
	id, err := v.Verify(mint(t, next, "kid-2", nil))
	if err != nil {
		t.Fatalf("Verify after rotation: %v", err)
	}
	if id.Email != "someone@example.com" {
		t.Errorf("email = %q", id.Email)
	}
}

func TestGuard(t *testing.T) {
	keys := newTestKeys(t, "kid-1")
	v := newVerifier(t, keys)

	var seen Identity
	var sawIdentity bool
	downstream := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen, sawIdentity = FromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})

	tests := []struct {
		name       string
		token      string
		devTrust   bool
		wantCode   int
		wantMail   string
		wantWhoami bool
	}{
		{
			"valid token",
			mint(t, keys, "kid-1", nil),
			false,
			http.StatusOK,
			"someone@example.com",
			true,
		},
		{
			"valid token with dev flag",
			mint(t, keys, "kid-1", nil),
			true,
			http.StatusOK,
			"someone@example.com",
			true,
		},
		{"no token", "", false, http.StatusUnauthorized, "", false},
		{"no token with dev flag", "", true, http.StatusOK, "", false},
		{"invalid token", "not.a.token", false, http.StatusUnauthorized, "", false},
		{
			"invalid token with dev flag",
			"not.a.token",
			true,
			http.StatusUnauthorized,
			"",
			false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			guard := Guard(downstream, v, tc.devTrust)
			req := httptest.NewRequest(http.MethodGet, "/api/v1/accounts", nil)
			if tc.token != "" {
				req.Header.Set(HeaderName, tc.token)
			}
			rec := httptest.NewRecorder()
			guard.ServeHTTP(rec, req)
			if rec.Code != tc.wantCode {
				t.Fatalf(
					"status = %d, want %d, body %s",
					rec.Code,
					tc.wantCode,
					rec.Body.String(),
				)
			}
			if tc.wantCode != http.StatusOK {
				return
			}
			if tc.wantWhoami && (!sawIdentity || seen.Email != tc.wantMail) {
				t.Fatalf(
					"identity = %+v (present %v), want email %q",
					seen,
					sawIdentity,
					tc.wantMail,
				)
			}
			if !tc.wantWhoami && sawIdentity {
				t.Fatalf("want no identity in the context, got %+v", seen)
			}
		})
	}
}

func TestGuardUnauthorizedBody(t *testing.T) {
	keys := newTestKeys(t, "kid-1")
	v := newVerifier(t, keys)
	guard := Guard(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), v, false)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	guard.ServeHTTP(rec, req)
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("content type = %q, want application/json", got)
	}
	if !strings.Contains(rec.Body.String(), `"code":"unauthorized"`) {
		t.Errorf("body = %s, want the unauthorized error code", rec.Body.String())
	}
}

func newCertServer(t *testing.T, keys *testKeys) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(keys.jwkDoc)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func base64RawURL(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}

func bigEndian(n int) []byte {
	if n == 0 {
		return []byte{0}
	}
	var out []byte
	for n > 0 {
		out = append([]byte{byte(n % 256)}, out...)
		n /= 256
	}
	return out
}

func TestGuardExemptWebhook(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := GuardExempt(
		next,
		NewVerifier("team.example.com", "aud"),
		false,
		http.MethodPost,
		"/api/v1/plaid/webhook",
	)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/plaid/webhook", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("webhook want 200 got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/transactions", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("other route want 401 got %d", rec.Code)
	}
}

// TestVerifyRejectsTokenWithoutEmail proves a service token or mTLS identity
// cannot pass as a person. Both carry a common name and no email claim.
func TestVerifyRejectsTokenWithoutEmail(t *testing.T) {
	keys := newTestKeys(t, "kid-1")
	v := newVerifier(t, keys)
	raw := mint(t, keys, "kid-1", func(c *jwt.MapClaims) {
		delete(*c, "email")
		(*c)["common_name"] = "service-token-client-id"
	})
	if _, err := v.Verify(raw); err == nil {
		t.Fatal("want error for a token without an email claim")
	}
}

// TestVerifyRejectsBlankEmail proves a whitespace email is not a person.
func TestVerifyRejectsBlankEmail(t *testing.T) {
	keys := newTestKeys(t, "kid-1")
	v := newVerifier(t, keys)
	raw := mint(t, keys, "kid-1", func(c *jwt.MapClaims) { (*c)["email"] = "   " })
	if _, err := v.Verify(raw); err == nil {
		t.Fatal("want error for a blank email claim")
	}
}

// TestVerifyUnknownKeyFetchIsRateLimited proves that a stream of tokens with an
// unknown key id does not cause one key fetch per token.
func TestVerifyUnknownKeyFetchIsRateLimited(t *testing.T) {
	keys := newTestKeys(t, "kid-1")
	var fetches int
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		fetches++
		mu.Unlock()
		_, _ = w.Write(keys.jwkDoc)
	}))
	t.Cleanup(srv.Close)
	v := NewVerifier("example.cloudflareaccess.com", "test-aud")
	v.certBaseURL = srv.URL

	unknown := mint(t, keys, "kid-unknown", nil)
	for i := 0; i < 20; i++ {
		if _, err := v.Verify(unknown); err == nil {
			t.Fatal("want an error for an unknown key id")
		}
	}
	mu.Lock()
	got := fetches
	mu.Unlock()
	if got != 1 {
		t.Fatalf("key fetches = %d, want 1", got)
	}
}

// TestVerifyRejectsWrongIssuer proves that a token from another Access team
// does not pass, even with the right audience and signature.
func TestVerifyRejectsWrongIssuer(t *testing.T) {
	keys := newTestKeys(t, "kid-1")
	v := newVerifier(t, keys)
	raw := mint(t, keys, "kid-1", func(c *jwt.MapClaims) {
		(*c)["iss"] = "https://other.cloudflareaccess.com"
	})
	if _, err := v.Verify(raw); err == nil {
		t.Fatal("want an error for a foreign issuer")
	}
}

// TestParseRSAKeyRejectsWeakKey proves that a small key is not usable.
func TestParseRSAKeyRejectsWeakKey(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	n := base64.RawURLEncoding.EncodeToString(priv.N.Bytes())
	e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(priv.E)).Bytes())
	if _, err := parseRSAKey(n, e); err == nil {
		t.Fatal("want an error for a 1024-bit key")
	}
}
