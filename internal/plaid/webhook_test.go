package plaid

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type stubWebhookClient struct {
	Client
	key     ecdsa.PublicKey
	err     error
	fetches int
}

func (s *stubWebhookClient) GetWebhookVerificationKey(
	ctx context.Context,
	keyID string,
) (ecdsa.PublicKey, error) {
	s.fetches++
	if s.err != nil {
		return ecdsa.PublicKey{}, s.err
	}
	return s.key, nil
}

func signWebhookToken(
	t *testing.T,
	priv *ecdsa.PrivateKey,
	kid string,
	iat time.Time,
	body []byte,
	hashOverride string,
) string {
	t.Helper()
	sum := sha256.Sum256(body)
	hash := hex.EncodeToString(sum[:])
	if hashOverride != "" {
		hash = hashOverride
	}
	claims := jwt.MapClaims{
		"iat":                 iat.Unix(),
		"request_body_sha256": hash,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	token.Header["kid"] = kid
	s, err := token.SignedString(priv)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return s
}

func TestWebhookVerifyValid(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(
		`{"webhook_type":"TRANSACTIONS","webhook_code":"SYNC_UPDATES_AVAILABLE","item_id":"item-1","initial_update_complete":true,"historical_update_complete":false}`,
	)
	client := &stubWebhookClient{key: priv.PublicKey}
	v := NewWebhookVerifier(client)
	now := time.Now()
	v.now = func() time.Time { return now }

	token := signWebhookToken(t, priv, "kid1", now.Add(-time.Minute), body, "")
	got, err := v.Verify(context.Background(), body, token)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if got.ItemID != "item-1" || got.WebhookCode != "SYNC_UPDATES_AVAILABLE" {
		t.Fatalf("payload = %#v", got)
	}
	if !got.InitialUpdateComplete || got.HistoricalUpdateComplete {
		t.Fatalf("flags = %#v", got)
	}
}

func TestWebhookVerifyInvalidSignature(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	other, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(
		`{"webhook_type":"TRANSACTIONS","webhook_code":"SYNC_UPDATES_AVAILABLE","item_id":"item-1"}`,
	)
	client := &stubWebhookClient{key: priv.PublicKey}
	v := NewWebhookVerifier(client)
	now := time.Now()
	v.now = func() time.Time { return now }
	token := signWebhookToken(t, other, "kid1", now.Add(-time.Minute), body, "")

	_, err = v.Verify(context.Background(), body, token)
	assertWebhookStatus(t, err, WebhookErrorUnauthorized)
}

func TestWebhookVerifyStaleToken(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(
		`{"webhook_type":"TRANSACTIONS","webhook_code":"SYNC_UPDATES_AVAILABLE","item_id":"item-1"}`,
	)
	client := &stubWebhookClient{key: priv.PublicKey}
	v := NewWebhookVerifier(client)
	now := time.Now()
	v.now = func() time.Time { return now }
	token := signWebhookToken(t, priv, "kid1", now.Add(-6*time.Minute), body, "")

	_, err = v.Verify(context.Background(), body, token)
	assertWebhookStatus(t, err, WebhookErrorUnauthorized)
}

func TestWebhookVerifyWrongHash(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(
		`{"webhook_type":"TRANSACTIONS","webhook_code":"SYNC_UPDATES_AVAILABLE","item_id":"item-1"}`,
	)
	client := &stubWebhookClient{key: priv.PublicKey}
	v := NewWebhookVerifier(client)
	now := time.Now()
	v.now = func() time.Time { return now }
	token := signWebhookToken(t, priv, "kid1", now.Add(-time.Minute), body, "deadbeef")

	_, err = v.Verify(context.Background(), body, token)
	assertWebhookStatus(t, err, WebhookErrorUnauthorized)
}

func TestWebhookVerifyKeyCache(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(
		`{"webhook_type":"TRANSACTIONS","webhook_code":"SYNC_UPDATES_AVAILABLE","item_id":"item-1"}`,
	)
	client := &stubWebhookClient{key: priv.PublicKey}
	v := NewWebhookVerifier(client)
	now := time.Now()
	v.now = func() time.Time { return now }

	for i := 0; i < 2; i++ {
		token := signWebhookToken(t, priv, "kid-cache", now.Add(-time.Minute), body, "")
		if _, err := v.Verify(context.Background(), body, token); err != nil {
			t.Fatalf("Verify %d: %v", i, err)
		}
	}
	if client.fetches != 1 {
		t.Fatalf("fetches = %d, want 1", client.fetches)
	}

	v.now = func() time.Time { return now.Add(25 * time.Hour) }
	token := signWebhookToken(t, priv, "kid-cache", now.Add(25*time.Hour-time.Minute), body, "")
	if _, err := v.Verify(context.Background(), body, token); err != nil {
		t.Fatalf("Verify after expiry: %v", err)
	}
	if client.fetches != 2 {
		t.Fatalf("fetches after expiry = %d, want 2", client.fetches)
	}
}

func TestWebhookVerifyKeyFetchFailure(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(
		`{"webhook_type":"TRANSACTIONS","webhook_code":"SYNC_UPDATES_AVAILABLE","item_id":"item-1"}`,
	)
	client := &stubWebhookClient{err: errors.New("boom")}
	v := NewWebhookVerifier(client)
	now := time.Now()
	v.now = func() time.Time { return now }
	token := signWebhookToken(t, priv, "kid1", now.Add(-time.Minute), body, "")

	_, err = v.Verify(context.Background(), body, token)
	assertWebhookStatus(t, err, WebhookErrorKeyFetch)
}

func TestWebhookVerifyRequest(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"webhook_type":"ITEM","webhook_code":"ERROR","item_id":"item-2"}`)
	client := &stubWebhookClient{key: priv.PublicKey}
	v := NewWebhookVerifier(client)
	now := time.Now()
	v.now = func() time.Time { return now }
	token := signWebhookToken(t, priv, "kid1", now.Add(-time.Minute), body, "")

	r := httptest.NewRequest(http.MethodPost, "/api/v1/plaid/webhook", bytes.NewReader(body))
	r.Header.Set("Plaid-Verification", token)
	got, err := v.VerifyRequest(context.Background(), r)
	if err != nil {
		t.Fatalf("VerifyRequest: %v", err)
	}
	if got.ItemID != "item-2" {
		t.Fatalf("payload = %#v", got)
	}
}

func assertWebhookStatus(t *testing.T, err error, want int) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with status %d", want)
	}
	var werr *WebhookVerificationError
	if !errors.As(err, &werr) {
		t.Fatalf("expected WebhookVerificationError, got %T: %v", err, err)
	}
	if werr.Status != want {
		t.Fatalf("status = %d, want %d (err=%v)", werr.Status, want, err)
	}
}

// TestWebhookUnknownKeyFetchIsRateLimited proves that a stream of requests with
// an unknown key id causes one key fetch, not one fetch per request. The
// endpoint is unauthenticated until verification succeeds.
func TestWebhookUnknownKeyFetchIsRateLimited(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(
		`{"webhook_type":"TRANSACTIONS","webhook_code":"SYNC_UPDATES_AVAILABLE","item_id":"item-1"}`,
	)
	client := &stubWebhookClient{err: errors.New("unknown key id")}
	v := NewWebhookVerifier(client)
	now := time.Now()
	v.now = func() time.Time { return now }

	token := signWebhookToken(t, priv, "kid-unknown", now.Add(-time.Minute), body, "")
	for i := 0; i < 20; i++ {
		_, err := v.Verify(context.Background(), body, token)
		if err == nil {
			t.Fatal("want an error for an unknown key id")
		}
	}
	if client.fetches != 1 {
		t.Fatalf("key fetches = %d, want 1", client.fetches)
	}
}

// TestWebhookRefetchesAfterKeyTTL proves the cache still refreshes after the
// cooldown and the key time to live.
func TestWebhookRefetchesAfterKeyTTL(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(
		`{"webhook_type":"TRANSACTIONS","webhook_code":"SYNC_UPDATES_AVAILABLE","item_id":"item-1"}`,
	)
	client := &stubWebhookClient{key: priv.PublicKey}
	v := NewWebhookVerifier(client)
	now := time.Now()
	v.now = func() time.Time { return now }

	token := signWebhookToken(t, priv, "kid1", now.Add(-time.Minute), body, "")
	if _, err := v.Verify(context.Background(), body, token); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if client.fetches != 1 {
		t.Fatalf("fetches = %d, want 1", client.fetches)
	}

	now = now.Add(webhookKeyTTL + time.Minute)
	token = signWebhookToken(t, priv, "kid1", now.Add(-time.Minute), body, "")
	if _, err := v.Verify(context.Background(), body, token); err != nil {
		t.Fatalf("Verify after ttl: %v", err)
	}
	if client.fetches != 2 {
		t.Fatalf("fetches = %d, want 2", client.fetches)
	}
}
