package api_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/muhan-alan-li/falcon/internal/api"
	"github.com/muhan-alan-li/falcon/internal/config"
	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/domain"
	"github.com/muhan-alan-li/falcon/internal/plaid"
)

type fakePlaidClient struct {
	createLinkToken  func(ctx context.Context, req plaid.LinkTokenRequest) (plaid.LinkTokenResponse, error)
	exchangeToken    func(ctx context.Context, publicToken string) (plaid.ExchangeResponse, error)
	getItem          func(ctx context.Context, accessToken string) (plaid.ItemResponse, error)
	getInstitution   func(ctx context.Context, institutionID string) (plaid.Institution, error)
	getAccounts      func(ctx context.Context, accessToken string) ([]plaid.BankAccount, error)
	syncTransactions func(ctx context.Context, accessToken, cursor string, count int, includeOriginalDescription bool) (plaid.SyncResponse, error)
	removeItem       func(ctx context.Context, accessToken string) error
	createUpdateLink func(ctx context.Context, accessToken, userID string) (plaid.LinkTokenResponse, error)
	getWebhookKey    func(ctx context.Context, keyID string) (ecdsa.PublicKey, error)
}

func (f *fakePlaidClient) CreateLinkToken(
	ctx context.Context,
	req plaid.LinkTokenRequest,
) (plaid.LinkTokenResponse, error) {
	if f.createLinkToken != nil {
		return f.createLinkToken(ctx, req)
	}
	return plaid.LinkTokenResponse{
		LinkToken:  "link",
		Expiration: time.Now().Add(time.Hour),
	}, nil
}

func (f *fakePlaidClient) ExchangePublicToken(
	ctx context.Context,
	publicToken string,
) (plaid.ExchangeResponse, error) {
	if f.exchangeToken != nil {
		return f.exchangeToken(ctx, publicToken)
	}
	return plaid.ExchangeResponse{AccessToken: "access-token", ItemID: "item-1"}, nil
}

func (f *fakePlaidClient) GetItem(
	ctx context.Context,
	accessToken string,
) (plaid.ItemResponse, error) {
	if f.getItem != nil {
		return f.getItem(ctx, accessToken)
	}
	return plaid.ItemResponse{Item: plaid.Item{ItemID: "item-1", InstitutionID: ""}}, nil
}

func (f *fakePlaidClient) GetInstitution(
	ctx context.Context,
	institutionID string,
) (plaid.Institution, error) {
	if f.getInstitution != nil {
		return f.getInstitution(ctx, institutionID)
	}
	return plaid.Institution{InstitutionID: institutionID, Name: "Test Bank"}, nil
}

func (f *fakePlaidClient) GetAccounts(
	ctx context.Context,
	accessToken string,
) ([]plaid.BankAccount, error) {
	if f.getAccounts != nil {
		return f.getAccounts(ctx, accessToken)
	}
	return []plaid.BankAccount{
		{
			AccountID: "pa1",
			Name:      "Checking",
			Type:      "depository",
			Subtype:   "checking",
			Balances:  plaid.AccountBalances{ISOCurrencyCode: "CAD"},
		},
	}, nil
}

func (f *fakePlaidClient) SyncTransactions(
	ctx context.Context,
	accessToken, cursor string,
	count int,
	includeOriginalDescription bool,
) (plaid.SyncResponse, error) {
	if f.syncTransactions != nil {
		return f.syncTransactions(
			ctx,
			accessToken,
			cursor,
			count,
			includeOriginalDescription,
		)
	}
	return plaid.SyncResponse{}, nil
}

func (f *fakePlaidClient) RemoveItem(ctx context.Context, accessToken string) error {
	if f.removeItem != nil {
		return f.removeItem(ctx, accessToken)
	}
	return nil
}

func (f *fakePlaidClient) CreateUpdateLinkToken(
	ctx context.Context,
	accessToken, userID string,
) (plaid.LinkTokenResponse, error) {
	if f.createUpdateLink != nil {
		return f.createUpdateLink(ctx, accessToken, userID)
	}
	return plaid.LinkTokenResponse{
		LinkToken:  "update-link",
		Expiration: time.Now().Add(time.Hour),
	}, nil
}

func (f *fakePlaidClient) GetWebhookVerificationKey(
	ctx context.Context,
	keyID string,
) (ecdsa.PublicKey, error) {
	if f.getWebhookKey != nil {
		return f.getWebhookKey(ctx, keyID)
	}
	return ecdsa.PublicKey{}, nil
}

func newPlaidServiceForTest(t *testing.T, st *db.Store, fc plaid.Client) *plaid.Service {
	t.Helper()
	cfg := config.Config{
		PlaidEnabled:  true,
		PlaidEnv:      "sandbox",
		PlaidClientID: "id",
		PlaidSecret:   "secret",
		PlaidTokenKey: "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=",
	}
	svc := &plaid.Service{
		Store:   st,
		Client:  fc,
		Config:  cfg,
		Webhook: plaid.NewWebhookVerifier(fc),
	}
	return svc
}

func newHandlerWithPlaid(t *testing.T) (*db.Store, http.Handler, *plaid.Service) {
	t.Helper()
	st, err := db.Open(filepath.Join(t.TempDir(), "budget.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := st.ApplyScript(context.Background(), testSeed); err != nil {
		t.Fatal(err)
	}
	fc := &fakePlaidClient{}
	svc := newPlaidServiceForTest(t, st, fc)
	h := api.New(
		st,
		api.Options{DevUserEmail: testEmail, AllowedEmails: testAllowedEmails, Plaid: svc},
	)
	return st, h, svc
}

func TestPlaidDisabledReturns503(t *testing.T) {
	_, h := newHandler(t)
	// link-token
	rec := doJSON(t, h, "POST", "/api/v1/plaid/link-token", map[string]any{"user_id": 1})
	if rec.Code != 503 {
		t.Fatalf("link-token want 503 got %d body=%s", rec.Code, rec.Body.String())
	}
	if errorCode(t, rec) != "plaid_disabled" {
		t.Fatalf("want plaid_disabled got %s", errorCode(t, rec))
	}
	// webhook
	rec = httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/plaid/webhook", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != 503 {
		t.Fatalf("webhook want 503 got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestPlaidLinkTokenItemLimit(t *testing.T) {
	st, h, _ := newHandlerWithPlaid(t)
	for _, id := range []string{"api-item-1", "api-item-2"} {
		if _, err := st.CreatePlaidItem(context.Background(), domain.PlaidItem{
			UserID: 1, PlaidItemID: id, Status: domain.PlaidItemActive,
		}, nil); err != nil {
			t.Fatal(err)
		}
	}
	rec := doJSON(t, h, "POST", "/api/v1/plaid/link-token", map[string]any{"user_id": 1})
	if rec.Code != 409 {
		t.Fatalf("want 409 got %d body=%s", rec.Code, rec.Body.String())
	}
	if errorCode(t, rec) != "plaid_item_limit" {
		t.Fatalf("want plaid_item_limit got %s", errorCode(t, rec))
	}
}

func TestPlaidWebhookNoSignature(t *testing.T) {
	_, h, _ := newHandlerWithPlaid(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/plaid/webhook", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("want 401 got %d body=%s", rec.Code, rec.Body.String())
	}
	if errorCode(t, rec) != "plaid_webhook_invalid" {
		t.Fatalf("want plaid_webhook_invalid got %s", errorCode(t, rec))
	}
}

func TestPlaidWebhookMethodNotAllowed(t *testing.T) {
	_, h, _ := newHandlerWithPlaid(t)
	rec := doJSON(t, h, "GET", "/api/v1/plaid/webhook", nil)
	if rec.Code != 405 {
		t.Fatalf("want 405 got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestAuthMeReportsPlaidEnabled(t *testing.T) {
	_, h, _ := newHandlerWithPlaid(t)
	rec := doJSON(t, h, "GET", "/api/v1/auth/me", nil)
	if rec.Code != 200 {
		t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
	}
	session := decode[domain.Session](t, rec)
	if !session.PlaidEnabled {
		t.Fatal("plaid_enabled want true")
	}
}

func TestAuthMeReportsConnectionsEnabled(t *testing.T) {
	st, _, svc := newHandlerWithPlaid(t)
	cases := []struct {
		name   string
		emails []string
		want   bool
	}{
		{"listed", []string{testEmail}, true},
		{"not listed", []string{"sam@example.com"}, false},
		{"empty", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := api.New(st, api.Options{
				DevUserEmail:      testEmail,
				AllowedEmails:     testAllowedEmails,
				ConnectionsEmails: tc.emails,
				Plaid:             svc,
			})
			rec := doJSON(t, h, "GET", "/api/v1/auth/me", nil)
			if rec.Code != 200 {
				t.Fatalf("want 200 got %d: %s", rec.Code, rec.Body.String())
			}
			session := decode[domain.Session](t, rec)
			if session.ConnectionsEnabled != tc.want {
				t.Fatalf(
					"connections_enabled = %t, want %t",
					session.ConnectionsEnabled,
					tc.want,
				)
			}
		})
	}
}

func TestPlaidWebhookAcceptsSignedEventAndDeduplicates(t *testing.T) {
	st, h, svc := newHandlerWithPlaid(t)
	ctx := context.Background()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	fc := svc.Client.(*fakePlaidClient)
	fc.getWebhookKey = func(context.Context, string) (ecdsa.PublicKey, error) {
		return key.PublicKey, nil
	}
	svc.Webhook = plaid.NewWebhookVerifier(fc)
	item, err := st.CreatePlaidItem(ctx, domain.PlaidItem{
		UserID: testUserID(t, st), PlaidItemID: "item-hook",
		Status: domain.PlaidItemActive,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(
		`{"webhook_type":"TRANSACTIONS","webhook_code":"SYNC_UPDATES_AVAILABLE","item_id":"item-hook","initial_update_complete":true}`,
	)
	sum := sha256.Sum256(body)
	claims := jwt.MapClaims{
		"iat":                 time.Now().Unix(),
		"request_body_sha256": hex.EncodeToString(sum[:]),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	token.Header["kid"] = "kid-1"
	signed, err := token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest("POST", "/api/v1/plaid/webhook", bytes.NewReader(body))
		req.Header.Set("Plaid-Verification", signed)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("webhook want 200 got %d: %s", rec.Code, rec.Body.String())
		}
	}
	var jobs int
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM plaid_sync_jobs WHERE item_id = ?`, item.ID).Scan(&jobs); err != nil {
		t.Fatal(err)
	}
	if jobs != 1 {
		t.Fatalf("duplicate webhook must create one job, got %d", jobs)
	}
	got, err := st.GetPlaidItem(ctx, item.ID)
	if err != nil || !got.InitialUpdateComplete {
		t.Fatalf("initial flag not stored: %+v %v", got, err)
	}
}

// TestAllowListAdmitsListedEmail proves the second gate passes an allowed email.
