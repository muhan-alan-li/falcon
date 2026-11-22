package plaid

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/muhan-alan-li/falcon/internal/config"
)

// Client is the Plaid API client used by the app.
type Client interface {
	CreateLinkToken(ctx context.Context, req LinkTokenRequest) (LinkTokenResponse, error)
	ExchangePublicToken(ctx context.Context, publicToken string) (ExchangeResponse, error)
	GetItem(ctx context.Context, accessToken string) (ItemResponse, error)
	GetInstitution(ctx context.Context, institutionID string) (Institution, error)
	GetAccounts(ctx context.Context, accessToken string) ([]BankAccount, error)
	SyncTransactions(
		ctx context.Context,
		accessToken, cursor string,
		count int,
		includeOriginalDescription bool,
	) (SyncResponse, error)
	RemoveItem(ctx context.Context, accessToken string) error
	CreateUpdateLinkToken(
		ctx context.Context,
		accessToken, clientUserID string,
	) (LinkTokenResponse, error)
	GetWebhookVerificationKey(ctx context.Context, keyID string) (ecdsa.PublicKey, error)
}

// Plaid rejects /link/token/create without these values in every mode.
const (
	linkClientName = "Budget"
	linkLanguage   = "en"
)

// linkCountryCodes holds the countries that Plaid may use for an Item.
var linkCountryCodes = []string{"CA"}

// HTTPClient calls the Plaid API over HTTPS.
type HTTPClient struct {
	baseURL     string
	clientID    string
	secret      string
	webhookURL  string
	redirectURI string
	httpClient  *http.Client

	limiter *rateLimiter
	sleep   func(time.Duration)
}

// NewHTTPClient returns a Plaid HTTP client for the configured environment.
func NewHTTPClient(cfg config.Config) *HTTPClient {
	return NewHTTPClientForBaseURL(
		cfg.PlaidBaseURL(),
		cfg.PlaidClientID,
		cfg.PlaidSecret,
		cfg.PlaidWebhookURL,
		cfg.PlaidRedirectURI,
	)
}

// NewHTTPClientForBaseURL returns a Plaid HTTP client for a base URL.
func NewHTTPClientForBaseURL(
	baseURL, clientID, secret, webhookURL, redirectURI string,
) *HTTPClient {
	return &HTTPClient{
		baseURL:     strings.TrimRight(baseURL, "/"),
		clientID:    clientID,
		secret:      secret,
		webhookURL:  webhookURL,
		redirectURI: redirectURI,
		httpClient:  &http.Client{Timeout: 20 * time.Second},
		limiter:     newRateLimiter(60, time.Minute),
		sleep:       time.Sleep,
	}
}

// SetHTTPClient sets the HTTP client used for requests.
func (c *HTTPClient) SetHTTPClient(hc *http.Client) {
	if hc != nil {
		c.httpClient = hc
	}
}

func (c *HTTPClient) CreateLinkToken(
	ctx context.Context,
	req LinkTokenRequest,
) (LinkTokenResponse, error) {
	body := LinkTokenRequest{
		ClientName:   linkClientName,
		Products:     []string{"transactions"},
		CountryCodes: linkCountryCodes,
		Language:     linkLanguage,
		User:         &LinkTokenUser{ClientUserID: req.ClientUserID},
		Webhook:      c.webhookURL,
		RedirectURI:  c.redirectURI,
		Transactions: &LinkTokenTransactions{DaysRequested: 90},
	}
	if req.Webhook != "" {
		body.Webhook = req.Webhook
	}
	if req.RedirectURI != "" {
		body.RedirectURI = req.RedirectURI
	}
	var out LinkTokenResponse
	if err := c.post(ctx, "/link/token/create", body, &out); err != nil {
		return LinkTokenResponse{}, err
	}
	return out, nil
}

func (c *HTTPClient) CreateUpdateLinkToken(
	ctx context.Context,
	accessToken, clientUserID string,
) (LinkTokenResponse, error) {
	body := map[string]any{
		"access_token":  accessToken,
		"client_name":   linkClientName,
		"country_codes": linkCountryCodes,
		"language":      linkLanguage,
		"user":          LinkTokenUser{ClientUserID: clientUserID},
	}
	if c.redirectURI != "" {
		body["redirect_uri"] = c.redirectURI
	}
	var out LinkTokenResponse
	if err := c.post(ctx, "/link/token/create", body, &out); err != nil {
		return LinkTokenResponse{}, err
	}
	return out, nil
}

func (c *HTTPClient) ExchangePublicToken(
	ctx context.Context,
	publicToken string,
) (ExchangeResponse, error) {
	body := map[string]string{"public_token": publicToken}
	var out ExchangeResponse
	if err := c.post(ctx, "/item/public_token/exchange", body, &out); err != nil {
		return ExchangeResponse{}, err
	}
	return out, nil
}

func (c *HTTPClient) GetItem(ctx context.Context, accessToken string) (ItemResponse, error) {
	body := map[string]string{"access_token": accessToken}
	var out ItemResponse
	if err := c.post(ctx, "/item/get", body, &out); err != nil {
		return ItemResponse{}, err
	}
	return out, nil
}

func (c *HTTPClient) GetInstitution(
	ctx context.Context,
	institutionID string,
) (Institution, error) {
	body := map[string]any{
		"institution_id": institutionID,
		"country_codes":  []string{"CA"},
	}
	var out struct {
		Institution Institution `json:"institution"`
	}
	if err := c.post(ctx, "/institutions/get_by_id", body, &out); err != nil {
		return Institution{}, err
	}
	return out.Institution, nil
}

func (c *HTTPClient) GetAccounts(ctx context.Context, accessToken string) ([]BankAccount, error) {
	body := map[string]string{"access_token": accessToken}
	var out AccountsResponse
	if err := c.post(ctx, "/accounts/get", body, &out); err != nil {
		return nil, err
	}
	return out.Accounts, nil
}

func (c *HTTPClient) SyncTransactions(
	ctx context.Context,
	accessToken, cursor string,
	count int,
	includeOriginalDescription bool,
) (SyncResponse, error) {
	body := map[string]any{
		"access_token": accessToken,
		"count":        count,
		"options": map[string]any{
			"include_original_description": includeOriginalDescription,
		},
	}
	if cursor != "" {
		body["cursor"] = cursor
	}
	var out SyncResponse
	if err := c.post(ctx, "/transactions/sync", body, &out); err != nil {
		return SyncResponse{}, err
	}
	return out, nil
}

func (c *HTTPClient) RemoveItem(ctx context.Context, accessToken string) error {
	body := map[string]string{"access_token": accessToken}
	return c.post(ctx, "/item/remove", body, &struct{}{})
}

func (c *HTTPClient) GetWebhookVerificationKey(
	ctx context.Context,
	keyID string,
) (ecdsa.PublicKey, error) {
	body := map[string]string{"key_id": keyID}
	var out struct {
		Key struct {
			Alg string `json:"alg"`
			Crv string `json:"crv"`
			Kid string `json:"kid"`
			Kty string `json:"kty"`
			Use string `json:"use"`
			X   string `json:"x"`
			Y   string `json:"y"`
		} `json:"key"`
	}
	if err := c.post(ctx, "/webhook_verification_key/get", body, &out); err != nil {
		return ecdsa.PublicKey{}, err
	}
	if out.Key.Kty != "EC" || out.Key.Crv != "P-256" {
		return ecdsa.PublicKey{}, fmt.Errorf("unsupported webhook verification key")
	}
	xBytes, err := base64.RawURLEncoding.DecodeString(out.Key.X)
	if err != nil {
		return ecdsa.PublicKey{}, fmt.Errorf("decode webhook key: %w", err)
	}
	yBytes, err := base64.RawURLEncoding.DecodeString(out.Key.Y)
	if err != nil {
		return ecdsa.PublicKey{}, fmt.Errorf("decode webhook key: %w", err)
	}
	return ecdsa.PublicKey{
		Curve: elliptic.P256(),
		X:     new(big.Int).SetBytes(xBytes),
		Y:     new(big.Int).SetBytes(yBytes),
	}, nil
}

func (c *HTTPClient) post(ctx context.Context, path string, body any, out any) error {
	if c.baseURL == "" {
		return fmt.Errorf("plaid base URL is not configured")
	}
	u, err := url.Parse(c.baseURL)
	if err != nil || u.Scheme != "https" {
		return fmt.Errorf("plaid base URL must use https")
	}
	endpoint := c.baseURL + path
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}

	// A retry repeats the request. A 429 is safe to repeat because Plaid
	// rejected the request before it ran. A 5xx or a network error is
	// ambiguous, so only a read-only path may repeat it.
	repeatable := readOnlyPath(path)

	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if err := c.limiter.Wait(ctx); err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(
			ctx,
			http.MethodPost,
			endpoint,
			bytes.NewReader(payload),
		)
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("PLAID-CLIENT-ID", c.clientID)
		req.Header.Set("PLAID-SECRET", c.secret)

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = err
			if attempt < 2 && repeatable {
				if d := backoffDelay(attempt, ""); d > 0 {
					c.sleep(d)
				}
				continue
			}
			return err
		}

		respBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 5<<20))
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			if attempt < 2 && retryableStatus(resp.StatusCode, repeatable) {
				c.sleep(backoffDelay(attempt, resp.Header.Get("Retry-After")))
				continue
			}
			return readErr
		}

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			if out == nil {
				return nil
			}
			// Some endpoints may return empty body on success; handle gracefully.
			if len(bytes.TrimSpace(respBody)) == 0 {
				return nil
			}
			if err := json.Unmarshal(respBody, out); err != nil {
				return err
			}
			return nil
		}

		var pErr PlaidError
		if err := json.Unmarshal(respBody, &pErr); err == nil && pErr.ErrorCode != "" {
			lastErr = &pErr
		} else {
			lastErr = fmt.Errorf("plaid request failed with status %d", resp.StatusCode)
		}

		if attempt < 2 && retryableStatus(resp.StatusCode, repeatable) {
			c.sleep(backoffDelay(attempt, resp.Header.Get("Retry-After")))
			continue
		}
		return lastErr
	}
	if lastErr != nil {
		return lastErr
	}
	return errors.New("plaid request failed")
}

// retryableStatus reports whether a status allows a retry. A rate limit is
// always retryable. A server error is retryable only for a read, because a
// repeated write can duplicate the effect.
func retryableStatus(status int, repeatable bool) bool {
	return status == http.StatusTooManyRequests ||
		(repeatable && shouldRetryStatus(status))
}

// readOnlyPath reports whether a Plaid path only reads. A repeated read cannot
// change state.
func readOnlyPath(path string) bool {
	switch path {
	case "/accounts/get", "/institutions/get_by_id", "/item/get",
		"/transactions/sync", "/webhook_verification_key/get":
		return true
	}
	return false
}

// maxRetryDelay caps a server-requested wait. Without the cap, one
// Retry-After value can hold a request open for an hour.
const maxRetryDelay = 10 * time.Second

func shouldRetryStatus(code int) bool {
	if code == http.StatusTooManyRequests {
		return true
	}
	return code >= 500 && code <= 599
}

func backoffDelay(attempt int, retryAfter string) time.Duration {
	if retryAfter != "" {
		if secs, err := strconv.Atoi(strings.TrimSpace(retryAfter)); err == nil &&
			secs >= 0 {
			return min(time.Duration(secs)*time.Second, maxRetryDelay)
		}
		if t, err := http.ParseTime(retryAfter); err == nil {
			d := time.Until(t)
			if d > 0 {
				return min(d, maxRetryDelay)
			}
		}
	}
	d := 200 * time.Millisecond
	for i := 0; i < attempt; i++ {
		d *= 2
	}
	return d
}

type rateLimiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	times  []time.Time
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{limit: limit, window: window}
}

func (r *rateLimiter) Wait(ctx context.Context) error {
	for {
		r.mu.Lock()
		now := time.Now()
		cutoff := now.Add(-r.window)
		n := 0
		for _, t := range r.times {
			if t.After(cutoff) {
				r.times[n] = t
				n++
			}
		}
		r.times = r.times[:n]
		if len(r.times) < r.limit {
			r.times = append(r.times, now)
			r.mu.Unlock()
			return nil
		}
		wait := r.window - now.Sub(r.times[0])
		if wait < 10*time.Millisecond {
			wait = 10 * time.Millisecond
		}
		r.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}

// ParsePlaidAmount converts a Plaid amount to app minor units.
// The function rejects values with more than two decimal places.
// It negates the Plaid sign.
func ParsePlaidAmount(n json.Number) (int64, error) {
	s := strings.TrimSpace(n.String())
	if s == "" {
		return 0, fmt.Errorf("amount is empty")
	}
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	} else if strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	if s == "" {
		return 0, fmt.Errorf("amount is not valid")
	}
	parts := strings.Split(s, ".")
	if len(parts) > 2 {
		return 0, fmt.Errorf("amount is not valid")
	}
	wholeStr := parts[0]
	if wholeStr == "" {
		return 0, fmt.Errorf("amount is not valid")
	}
	for _, r := range wholeStr {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("amount is not valid")
		}
	}
	whole, err := strconv.ParseInt(wholeStr, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("amount is not valid")
	}
	frac := int64(0)
	if len(parts) == 2 {
		fracStr := parts[1]
		if len(fracStr) > 2 {
			return 0, fmt.Errorf("amount has more than two decimal places")
		}
		for _, r := range fracStr {
			if r < '0' || r > '9' {
				return 0, fmt.Errorf("amount is not valid")
			}
		}
		switch len(fracStr) {
		case 0:
			frac = 0
		case 1:
			v, err := strconv.ParseInt(fracStr, 10, 64)
			if err != nil {
				return 0, fmt.Errorf("amount is not valid")
			}
			frac = v * 10
		case 2:
			v, err := strconv.ParseInt(fracStr, 10, 64)
			if err != nil {
				return 0, fmt.Errorf("amount is not valid")
			}
			frac = v
		}
	}
	total := whole*100 + frac
	// Plaid uses a positive value for money out. The app uses a negative value for money out.
	if neg {
		total = -total
	}
	return -total, nil
}
