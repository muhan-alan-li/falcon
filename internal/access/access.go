// Package access verifies Cloudflare Access tokens and guards HTTP routes.
//
// Cloudflare Access adds a signed JWT to every request that passes the
// Access policy. The header is Cf-Access-Jwt-Assertion. The server checks
// the signature against the Cloudflare public keys, checks the audience tag,
// and maps the email claim to the caller identity.
package access

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// HeaderName is the request header that carries the Cloudflare Access token.
const HeaderName = "Cf-Access-Jwt-Assertion"

// Identity is the authenticated caller.
type Identity struct {
	Email string
}

type ctxKey struct{}

// WithIdentity stores the identity in the context.
func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// FromContext returns the identity that the guard stored. It returns false
// when the request carried no verified token.
func FromContext(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(ctxKey{}).(Identity)
	return id, ok
}

// Verifier checks Cloudflare Access tokens. It fetches the Cloudflare public
// keys once and refreshes them after a signature check fails on an unknown
// key id.
type Verifier struct {
	teamDomain  string
	audience    string
	certBaseURL string
	httpClient  *http.Client
	now         func() time.Time

	mu          sync.Mutex
	keys        map[string]*rsa.PublicKey
	lastRefresh time.Time

	// refreshMu serializes key fetches, so a burst of requests causes one
	// fetch and not one fetch per request.
	refreshMu sync.Mutex
}

// keyRefreshInterval is the minimum time between two key fetches. Cloudflare
// rotates keys rarely. Without this limit, a stream of tokens with an unknown
// key id turns every request into an outbound fetch.
const keyRefreshInterval = 30 * time.Second

// errKeyRefreshCooldown means the key set was fetched too recently.
var errKeyRefreshCooldown = errors.New("access key refresh is in cooldown")

// NewVerifier returns a verifier for one Access application.
// teamDomain is the team domain, for example example.cloudflareaccess.com.
// audience is the Access application audience tag (AUD).
func NewVerifier(teamDomain, audience string) *Verifier {
	teamDomain = strings.TrimPrefix(teamDomain, "https://")
	teamDomain = strings.TrimSuffix(teamDomain, "/")
	return &Verifier{
		teamDomain:  teamDomain,
		audience:    audience,
		certBaseURL: "https://" + teamDomain,
		httpClient:  &http.Client{Timeout: 10 * time.Second},
		now:         time.Now,
		keys:        map[string]*rsa.PublicKey{},
	}
}

// claims is the token payload. Cloudflare puts the member email in the
// email claim and the application tag in aud.
type claims struct {
	jwt.RegisteredClaims
	Email string `json:"email"`
}

// Verify checks one raw token and returns the caller identity.
func (v *Verifier) Verify(raw string) (Identity, error) {
	if v.teamDomain == "" || v.audience == "" {
		return Identity{}, errors.New("access verifier is not configured")
	}
	token, err := jwt.ParseWithClaims(raw, &claims{}, v.keyfunc,
		jwt.WithValidMethods([]string{"RS256"}),
		jwt.WithAudience(v.audience),
		jwt.WithIssuer("https://"+v.teamDomain),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(v.now),
	)
	if err != nil {
		return Identity{}, fmt.Errorf("access token check failed: %w", err)
	}
	c, ok := token.Claims.(*claims)
	if !ok {
		return Identity{}, errors.New("access token check failed: unexpected claims")
	}
	// A machine identity (service token or mTLS certificate) has no email
	// claim. This app admits people only, so the token is not valid here.
	email := strings.TrimSpace(c.Email)
	if email == "" {
		return Identity{}, errors.New("access token check failed: token has no email claim")
	}
	return Identity{Email: email}, nil
}

// keyfunc returns the public key for the token key id. It refreshes the key
// cache at most once per keyRefreshInterval, because Cloudflare can rotate keys
// and an unknown key id must not cause one fetch per request.
func (v *Verifier) keyfunc(token *jwt.Token) (any, error) {
	kid, _ := token.Header["kid"].(string)
	if kid == "" {
		return nil, errors.New("access token has no key id")
	}
	if key := v.lookupKey(kid); key != nil {
		return key, nil
	}
	if err := v.refreshIfStale(kid); err != nil {
		if errors.Is(err, errKeyRefreshCooldown) {
			return nil, fmt.Errorf("access token has unknown key id %q", kid)
		}
		return nil, fmt.Errorf("access key refresh failed: %w", err)
	}
	if key := v.lookupKey(kid); key != nil {
		return key, nil
	}
	return nil, fmt.Errorf("access token has unknown key id %q", kid)
}

// refreshIfStale fetches the key set when the cooldown has passed and kid is
// still unknown. Concurrent callers share one fetch.
func (v *Verifier) refreshIfStale(kid string) error {
	v.refreshMu.Lock()
	defer v.refreshMu.Unlock()
	// A request that waited here may already see the new keys.
	if key := v.lookupKey(kid); key != nil {
		return nil
	}
	v.mu.Lock()
	last := v.lastRefresh
	v.mu.Unlock()
	now := v.now()
	if !last.IsZero() && now.Sub(last) < keyRefreshInterval {
		return errKeyRefreshCooldown
	}
	// Record the attempt before the fetch, so a failing endpoint also
	// cools down.
	v.mu.Lock()
	v.lastRefresh = now
	v.mu.Unlock()
	return v.refreshKeys()
}

func (v *Verifier) lookupKey(kid string) *rsa.PublicKey {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.keys[kid]
}

func (v *Verifier) refreshKeys() error {
	url := v.certBaseURL + "/cdn-cgi/access/certs"
	resp, err := v.httpClient.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("key endpoint returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	var doc struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return err
	}
	keys := map[string]*rsa.PublicKey{}
	for _, k := range doc.Keys {
		if k.Kty != "RSA" {
			continue
		}
		key, err := parseRSAKey(k.N, k.E)
		if err != nil {
			continue
		}
		keys[k.Kid] = key
	}
	if len(keys) == 0 {
		return errors.New("key endpoint returned no RSA keys")
	}
	v.mu.Lock()
	v.keys = keys
	v.mu.Unlock()
	return nil
}

func parseRSAKey(n, e string) (*rsa.PublicKey, error) {
	rawN, err := base64.RawURLEncoding.DecodeString(n)
	if err != nil {
		return nil, err
	}
	rawE, err := base64.RawURLEncoding.DecodeString(e)
	if err != nil {
		return nil, err
	}
	modulus := new(big.Int).SetBytes(rawN)
	exponent := new(big.Int).SetBytes(rawE)
	if modulus.BitLen() < 2048 || exponent.Int64() < 3 {
		return nil, errors.New("access key is too weak")
	}
	return &rsa.PublicKey{N: modulus, E: int(exponent.Int64())}, nil
}

// Guard rejects a request without a valid Access token. When devTrustLocal is
// true, a request with no token passes as a local development request. A
// request with a token must always carry a valid token, also in development.
func Guard(next http.Handler, v *Verifier, devTrustLocal bool) http.Handler {
	return GuardExempt(next, v, devTrustLocal, "", "")
}

// GuardExempt is like Guard but skips access checks for requests that match the
// exact method and path.
func GuardExempt(
	next http.Handler,
	v *Verifier,
	devTrustLocal bool,
	method, path string,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if method != "" && path != "" && r.Method == method && r.URL.Path == path {
			next.ServeHTTP(w, r)
			return
		}
		raw := r.Header.Get(HeaderName)
		if raw == "" && devTrustLocal {
			next.ServeHTTP(w, r)
			return
		}
		id, err := v.Verify(raw)
		if err != nil {
			writeUnauthorized(w, "sign in through Cloudflare Access to use this app")
			return
		}
		next.ServeHTTP(w, r.WithContext(WithIdentity(r.Context(), id)))
	})
}

// writeUnauthorized sends the error body shape from docs/api.md.
func writeUnauthorized(w http.ResponseWriter, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	body := `{"error":{"code":"unauthorized","message":"` + message + `"}}`
	_, _ = io.WriteString(w, body)
}
