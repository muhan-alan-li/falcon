package plaid

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	webhookMaxBodyBytes = 1 << 20
	webhookKeyTTL       = 24 * time.Hour
	webhookTimeSkew     = 5 * time.Minute
)

// webhookKeyFetchInterval is the minimum time between two key fetches. A
// webhook request is unauthenticated until verification succeeds, and the
// caller controls the key id. Without this limit, each request with an unknown
// key id causes one outbound fetch.
const webhookKeyFetchInterval = 30 * time.Second

// Webhook error kinds.
const (
	WebhookErrorUnauthorized = http.StatusUnauthorized
	WebhookErrorKeyFetch     = http.StatusInternalServerError
)

// WebhookVerificationError reports a webhook verification failure.
type WebhookVerificationError struct {
	Status int
	Err    error
}

func (e *WebhookVerificationError) Error() string {
	if e == nil || e.Err == nil {
		if e != nil && e.Status == WebhookErrorKeyFetch {
			return "webhook verification key fetch failed"
		}
		return "webhook verification failed"
	}
	return e.Err.Error()
}

func (e *WebhookVerificationError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// WebhookVerifier verifies Plaid webhook requests.
type WebhookVerifier struct {
	client Client
	now    func() time.Time

	mu        sync.Mutex
	keys      map[string]cachedWebhookKey
	lastFetch time.Time

	// fetchMu serializes key fetches, so a burst of requests causes one
	// fetch and not one fetch per request.
	fetchMu sync.Mutex
}

type cachedWebhookKey struct {
	key     ecdsa.PublicKey
	expires time.Time
}

// NewWebhookVerifier returns a webhook verifier.
func NewWebhookVerifier(client Client) *WebhookVerifier {
	return &WebhookVerifier{
		client: client,
		now:    time.Now,
		keys:   map[string]cachedWebhookKey{},
	}
}

// VerifyRequest reads and verifies a Plaid webhook request.
// It returns the parsed payload and a distinct error kind for status mapping.
func (v *WebhookVerifier) VerifyRequest(ctx context.Context, r *http.Request) (Webhook, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, webhookMaxBodyBytes+1))
	if err != nil {
		return Webhook{}, &WebhookVerificationError{
			Status: WebhookErrorUnauthorized,
			Err:    fmt.Errorf("read webhook body: %w", err),
		}
	}
	if len(body) > webhookMaxBodyBytes {
		return Webhook{}, &WebhookVerificationError{
			Status: WebhookErrorUnauthorized,
			Err:    errors.New("webhook body is too large"),
		}
	}
	tokenString := strings.TrimSpace(r.Header.Get("Plaid-Verification"))
	if tokenString == "" {
		return Webhook{}, &WebhookVerificationError{
			Status: WebhookErrorUnauthorized,
			Err:    errors.New("webhook verification header is required"),
		}
	}
	return v.Verify(ctx, body, tokenString)
}

// Verify verifies a Plaid webhook body and verification token.
func (v *WebhookVerifier) Verify(
	ctx context.Context,
	body []byte,
	tokenString string,
) (Webhook, error) {
	if tokenString == "" {
		return Webhook{}, &WebhookVerificationError{
			Status: WebhookErrorUnauthorized,
			Err:    errors.New("webhook verification header is required"),
		}
	}

	parser := jwt.NewParser(jwt.WithValidMethods([]string{"ES256"}))
	claims := jwt.MapClaims{}
	token, err := parser.ParseWithClaims(
		tokenString,
		claims,
		func(token *jwt.Token) (any, error) {
			if alg, _ := token.Header["alg"].(string); alg != "ES256" {
				return nil, errors.New("webhook token algorithm is not valid")
			}
			kid, _ := token.Header["kid"].(string)
			if kid == "" {
				return nil, errors.New("webhook token key id is required")
			}
			key, err := v.getKey(ctx, kid)
			if err != nil {
				return nil, err
			}
			return &key, nil
		},
	)
	if err != nil {
		var werr *WebhookVerificationError
		if errors.As(err, &werr) {
			return Webhook{}, werr
		}
		// jwt may wrap keyfunc error; detect key fetch failures.
		if isKeyFetchError(err) {
			return Webhook{}, &WebhookVerificationError{
				Status: WebhookErrorKeyFetch,
				Err:    err,
			}
		}
		return Webhook{}, &WebhookVerificationError{
			Status: WebhookErrorUnauthorized,
			Err:    fmt.Errorf("verify webhook token: %w", err),
		}
	}
	if !token.Valid {
		return Webhook{}, &WebhookVerificationError{
			Status: WebhookErrorUnauthorized,
			Err:    errors.New("webhook token is not valid"),
		}
	}

	if err := v.verifyIssuedAt(claims); err != nil {
		return Webhook{}, &WebhookVerificationError{
			Status: WebhookErrorUnauthorized,
			Err:    err,
		}
	}
	if err := verifyBodyHash(body, claims); err != nil {
		return Webhook{}, &WebhookVerificationError{
			Status: WebhookErrorUnauthorized,
			Err:    err,
		}
	}

	var payload Webhook
	if err := json.Unmarshal(body, &payload); err != nil {
		return Webhook{}, &WebhookVerificationError{
			Status: WebhookErrorUnauthorized,
			Err:    fmt.Errorf("parse webhook body: %w", err),
		}
	}
	return payload, nil
}

func (v *WebhookVerifier) getKey(ctx context.Context, kid string) (ecdsa.PublicKey, error) {
	now := v.now()
	if key, ok := v.cachedKey(kid, now); ok {
		return key, nil
	}

	v.fetchMu.Lock()
	defer v.fetchMu.Unlock()
	// A request that waited here may already see the new key.
	if key, ok := v.cachedKey(kid, now); ok {
		return key, nil
	}

	v.mu.Lock()
	last := v.lastFetch
	v.mu.Unlock()
	if !last.IsZero() && now.Sub(last) < webhookKeyFetchInterval {
		return ecdsa.PublicKey{}, &WebhookVerificationError{
			Status: WebhookErrorKeyFetch,
			Err:    errors.New("webhook verification key fetch is in cooldown"),
		}
	}
	// Record the attempt before the fetch, so a failing endpoint also cools
	// down.
	v.mu.Lock()
	v.lastFetch = now
	v.mu.Unlock()

	key, err := v.client.GetWebhookVerificationKey(ctx, kid)
	if err != nil {
		return ecdsa.PublicKey{}, &WebhookVerificationError{
			Status: WebhookErrorKeyFetch,
			Err:    fmt.Errorf("fetch webhook verification key: %w", err),
		}
	}

	v.mu.Lock()
	v.keys[kid] = cachedWebhookKey{key: key, expires: now.Add(webhookKeyTTL)}
	v.mu.Unlock()
	return key, nil
}

func (v *WebhookVerifier) cachedKey(kid string, now time.Time) (ecdsa.PublicKey, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	cached, ok := v.keys[kid]
	if !ok || !now.Before(cached.expires) {
		return ecdsa.PublicKey{}, false
	}
	return cached.key, true
}

func (v *WebhookVerifier) verifyIssuedAt(claims jwt.MapClaims) error {
	iat, err := claims.GetIssuedAt()
	if err != nil || iat == nil {
		return errors.New("webhook token issued-at time is required")
	}
	now := v.now()
	if iat.Time.Before(now.Add(-webhookTimeSkew)) || iat.Time.After(now.Add(webhookTimeSkew)) {
		return errors.New("webhook token issued-at time is not valid")
	}
	return nil
}

func verifyBodyHash(body []byte, claims jwt.MapClaims) error {
	want, _ := claims["request_body_sha256"].(string)
	if want == "" {
		return errors.New("webhook body hash is required")
	}
	sum := sha256.Sum256(body)
	got := hex.EncodeToString(sum[:])
	if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		return errors.New("webhook body hash does not match")
	}
	return nil
}

type keyFetchMarker interface {
	webhookKeyFetch()
}

func (e *WebhookVerificationError) webhookKeyFetch() {}

func isKeyFetchError(err error) bool {
	var werr *WebhookVerificationError
	if errors.As(err, &werr) {
		return werr.Status == WebhookErrorKeyFetch
	}
	return false
}
