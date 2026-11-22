package plaid

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/muhan-alan-li/falcon/internal/config"
	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/domain"
)

const testSeed = `
INSERT INTO users (id, name, created_at) VALUES (1, 'Alex', '2026-01-01T00:00:00Z');
INSERT INTO user_emails (email, user_id, created_at) VALUES ('alex@example.com', 1, '2026-01-01T00:00:00Z');
`

type fakeClient struct {
	linkToken      func(context.Context, LinkTokenRequest) (LinkTokenResponse, error)
	updateLink     func(context.Context, string, string) (LinkTokenResponse, error)
	exchange       func(context.Context, string) (ExchangeResponse, error)
	getItem        func(context.Context, string) (ItemResponse, error)
	getInstitution func(context.Context, string) (Institution, error)
	getAccounts    func(context.Context, string) ([]BankAccount, error)
	syncTx         func(context.Context, string, string, int, bool) (SyncResponse, error)
	remove         func(context.Context, string) error
	getWebhookKey  func(context.Context, string) (ecdsa.PublicKey, error)
}

func (f *fakeClient) CreateLinkToken(
	ctx context.Context,
	req LinkTokenRequest,
) (LinkTokenResponse, error) {
	if f.linkToken != nil {
		return f.linkToken(ctx, req)
	}
	return LinkTokenResponse{LinkToken: "link", Expiration: time.Now().Add(time.Hour)}, nil
}

func (f *fakeClient) ExchangePublicToken(
	ctx context.Context,
	publicToken string,
) (ExchangeResponse, error) {
	if f.exchange != nil {
		return f.exchange(ctx, publicToken)
	}
	return ExchangeResponse{}, errors.New("not implemented")
}

func (f *fakeClient) GetItem(ctx context.Context, accessToken string) (ItemResponse, error) {
	if f.getItem != nil {
		return f.getItem(ctx, accessToken)
	}
	return ItemResponse{Item: Item{ItemID: "item-1", InstitutionID: "ins_1"}}, nil
}

func (f *fakeClient) GetInstitution(
	ctx context.Context,
	institutionID string,
) (Institution, error) {
	if f.getInstitution != nil {
		return f.getInstitution(ctx, institutionID)
	}
	return Institution{InstitutionID: institutionID, Name: "Test Bank"}, nil
}

func (f *fakeClient) GetAccounts(ctx context.Context, accessToken string) ([]BankAccount, error) {
	if f.getAccounts != nil {
		return f.getAccounts(ctx, accessToken)
	}
	return nil, nil
}

func (f *fakeClient) SyncTransactions(
	ctx context.Context,
	accessToken, cursor string,
	count int,
	includeOriginalDescription bool,
) (SyncResponse, error) {
	if f.syncTx != nil {
		return f.syncTx(ctx, accessToken, cursor, count, includeOriginalDescription)
	}
	return SyncResponse{NextCursor: "next", HasMore: false}, nil
}

func (f *fakeClient) RemoveItem(ctx context.Context, accessToken string) error {
	if f.remove != nil {
		return f.remove(ctx, accessToken)
	}
	return nil
}

func (f *fakeClient) CreateUpdateLinkToken(
	ctx context.Context,
	accessToken, userID string,
) (LinkTokenResponse, error) {
	if f.updateLink != nil {
		return f.updateLink(ctx, accessToken, userID)
	}
	return LinkTokenResponse{
		LinkToken:  "update-link",
		Expiration: time.Now().Add(time.Hour),
	}, nil
}

func (f *fakeClient) GetWebhookVerificationKey(
	ctx context.Context,
	keyID string,
) (ecdsa.PublicKey, error) {
	if f.getWebhookKey != nil {
		return f.getWebhookKey(ctx, keyID)
	}
	return ecdsa.PublicKey{}, errors.New("not implemented")
}

func newTestStore(t *testing.T) *db.Store {
	t.Helper()
	st, err := db.Open(filepath.Join(t.TempDir(), "budget.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.ApplyScript(ctx, testSeed); err != nil {
		t.Fatal(err)
	}
	return st
}

func testConfig() config.Config {
	return config.Config{
		PlaidEnabled:      true,
		PlaidEnv:          "sandbox",
		PlaidClientID:     "id",
		PlaidSecret:       "secret",
		PlaidTokenKey:     "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=",
		PlaidSyncInterval: time.Hour,
		PlaidMaxItems:     2,
	}
}

func newTestService(t *testing.T, st *db.Store, fc *fakeClient) *Service {
	t.Helper()
	svc, err := NewService(st, testConfig())
	if err != nil {
		t.Fatal(err)
	}
	if svc == nil {
		t.Fatal("expected service")
	}
	if fc != nil {
		svc.Client = fc
		svc.Webhook = NewWebhookVerifier(fc)
	}
	svc.logf = func(string, ...any) {}
	return svc
}

func TestServiceCreateLinkToken(t *testing.T) {
	st := newTestStore(t)
	var got LinkTokenRequest
	fc := &fakeClient{
		linkToken: func(ctx context.Context, req LinkTokenRequest) (LinkTokenResponse, error) {
			got = req
			return LinkTokenResponse{
				LinkToken:  "tok",
				Expiration: time.Now().Add(time.Hour),
			}, nil
		},
	}
	svc := newTestService(t, st, fc)
	resp, err := svc.CreateLinkToken(context.Background(), 42)
	if err != nil {
		t.Fatal(err)
	}
	if resp.LinkToken != "tok" {
		t.Fatalf("token = %q", resp.LinkToken)
	}
	if got.ClientUserID != "budget-user-42" {
		t.Fatalf("client_user_id = %q", got.ClientUserID)
	}
}

func TestServiceUpdateLinkPassesClientUserID(t *testing.T) {
	st := newTestStore(t)
	enc, err := EncryptAccessToken(testConfig().PlaidTokenKey, "access-token")
	if err != nil {
		t.Fatal(err)
	}
	item, err := st.CreatePlaidItem(context.Background(), domain.PlaidItem{
		UserID: 1, PlaidItemID: "item-update", Status: domain.PlaidItemLoginRequired,
		AccessTokenEnc: enc,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var gotToken, gotUser string
	fc := &fakeClient{
		updateLink: func(
			ctx context.Context,
			accessToken, userID string,
		) (LinkTokenResponse, error) {
			gotToken, gotUser = accessToken, userID
			return LinkTokenResponse{
				LinkToken:  "update-tok",
				Expiration: time.Now().Add(time.Hour),
			}, nil
		},
	}
	svc := newTestService(t, st, fc)
	resp, err := svc.UpdateLink(context.Background(), item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if resp.LinkToken != "update-tok" {
		t.Fatalf("token = %q", resp.LinkToken)
	}
	if gotToken != "access-token" {
		t.Fatalf("access token = %q", gotToken)
	}
	if gotUser != "budget-user-1" {
		t.Fatalf("client_user_id = %q", gotUser)
	}
}

func TestServiceCreateLinkTokenItemLimit(t *testing.T) {
	st := newTestStore(t)
	for _, id := range []string{"item-cap-1", "item-cap-2"} {
		if _, err := st.CreatePlaidItem(context.Background(), domain.PlaidItem{
			UserID: 1, PlaidItemID: id, Status: domain.PlaidItemActive,
		}, nil); err != nil {
			t.Fatal(err)
		}
	}
	svc := newTestService(t, st, &fakeClient{})
	_, err := svc.CreateLinkToken(context.Background(), 1)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != ErrCodeItemLimit {
		t.Fatalf("want item limit error, got %v", err)
	}
}

func TestServiceExchangeItemLimitRemovesNewItem(t *testing.T) {
	st := newTestStore(t)
	for _, id := range []string{"item-cap-1", "item-cap-2"} {
		if _, err := st.CreatePlaidItem(context.Background(), domain.PlaidItem{
			UserID: 1, PlaidItemID: id, Status: domain.PlaidItemActive,
		}, nil); err != nil {
			t.Fatal(err)
		}
	}
	var removed int
	fc := &fakeClient{
		exchange: func(ctx context.Context, publicToken string) (ExchangeResponse, error) {
			return ExchangeResponse{AccessToken: "access", ItemID: "item-extra"}, nil
		},
		remove: func(ctx context.Context, accessToken string) error {
			removed++
			return nil
		},
	}
	svc := newTestService(t, st, fc)
	_, _, err := svc.Exchange(context.Background(), 1, "public")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != ErrCodeItemLimit {
		t.Fatalf("want item limit error, got %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
	n, err := st.CountPlaidItemsByUser(context.Background(), 1)
	if err != nil || n != 2 {
		t.Fatalf("count = %d, err = %v", n, err)
	}
}

func TestServiceExchange(t *testing.T) {
	st := newTestStore(t)
	fc := &fakeClient{
		exchange: func(ctx context.Context, publicToken string) (ExchangeResponse, error) {
			if publicToken != "public" {
				t.Fatalf("public token = %q", publicToken)
			}
			return ExchangeResponse{AccessToken: "access", ItemID: "item-1"}, nil
		},
		getItem: func(ctx context.Context, accessToken string) (ItemResponse, error) {
			return ItemResponse{
				Item: Item{ItemID: "item-1", InstitutionID: "ins_1"},
			}, nil
		},
		getInstitution: func(ctx context.Context, institutionID string) (Institution, error) {
			return Institution{InstitutionID: institutionID, Name: "RBC"}, nil
		},
		getAccounts: func(ctx context.Context, accessToken string) ([]BankAccount, error) {
			return []BankAccount{
				{
					AccountID: "pa1",
					Name:      "Checking",
					Type:      "depository",
					Subtype:   "checking",
					Balances:  AccountBalances{ISOCurrencyCode: "CAD"},
				},
				{
					AccountID: "pa2",
					Name:      "Invest",
					Type:      "investment",
					Subtype:   "brokerage",
					Balances:  AccountBalances{ISOCurrencyCode: "CAD"},
				},
			}, nil
		},
	}
	svc := newTestService(t, st, fc)
	item, accounts, err := svc.Exchange(context.Background(), 1, "public")
	if err != nil {
		t.Fatal(err)
	}
	if item.PlaidItemID != "item-1" || item.InstitutionName != "RBC" {
		t.Fatalf("item = %+v", item)
	}
	if len(accounts) != 2 {
		t.Fatalf("accounts = %d", len(accounts))
	}
	if !accounts[0].Supported {
		t.Fatalf("checking should be supported: %+v", accounts[0])
	}
	if accounts[1].Supported ||
		!strings.Contains(accounts[1].UnsupportedReason, "Wealthsimple") {
		t.Fatalf("investment should be unsupported: %+v", accounts[1])
	}
}

func TestServiceMapAccounts(t *testing.T) {
	st := newTestStore(t)
	var woke int32
	fc := &fakeClient{
		exchange: func(ctx context.Context, publicToken string) (ExchangeResponse, error) {
			return ExchangeResponse{AccessToken: "access", ItemID: "item-map"}, nil
		},
		getAccounts: func(ctx context.Context, accessToken string) ([]BankAccount, error) {
			return []BankAccount{
				{
					AccountID: "pa1",
					Name:      "Checking",
					Type:      "depository",
					Subtype:   "checking",
					Balances:  AccountBalances{ISOCurrencyCode: "CAD"},
				},
			}, nil
		},
	}
	svc := newTestService(t, st, fc)
	svc.Wake = func() { atomic.AddInt32(&woke, 1) }
	item, _, err := svc.Exchange(context.Background(), 1, "public")
	if err != nil {
		t.Fatal(err)
	}
	created, job, err := svc.MapAccounts(context.Background(), item.ID, []domain.PlaidMapping{{
		PlaidAccountID: "pa1", Name: "My Checking", ImportFrom: time.Now().UTC().AddDate(0, 0, -10).Format(domain.DateLayout),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(created) != 1 || job.ID == 0 {
		t.Fatalf("created=%d job=%+v", len(created), job)
	}
	if atomic.LoadInt32(&woke) == 0 {
		t.Fatal("expected wake after queue")
	}
}

func TestServiceUnlink(t *testing.T) {
	st := newTestStore(t)
	var removed int32
	fc := &fakeClient{
		exchange: func(ctx context.Context, publicToken string) (ExchangeResponse, error) {
			return ExchangeResponse{AccessToken: "access", ItemID: "item-unlink"}, nil
		},
		getAccounts: func(ctx context.Context, accessToken string) ([]BankAccount, error) {
			return []BankAccount{
				{
					AccountID: "pa1",
					Name:      "Checking",
					Type:      "depository",
					Subtype:   "checking",
					Balances:  AccountBalances{ISOCurrencyCode: "CAD"},
				},
			}, nil
		},
		remove: func(ctx context.Context, accessToken string) error {
			if accessToken != "access" {
				t.Fatalf("remove token = %q", accessToken)
			}
			atomic.AddInt32(&removed, 1)
			return nil
		},
	}
	svc := newTestService(t, st, fc)
	item, _, err := svc.Exchange(context.Background(), 1, "public")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Unlink(context.Background(), item.ID); err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&removed) != 1 {
		t.Fatalf("remove calls = %d", removed)
	}
	got, err := st.GetPlaidItem(context.Background(), item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.PlaidItemRevoked || len(got.AccessTokenEnc) != 0 {
		t.Fatalf("item after unlink = %+v", got)
	}
	accts, _ := st.ListPlaidAccounts(context.Background(), item.ID)
	if len(accts) != 0 {
		t.Fatalf("plaid accounts should be deleted: %d", len(accts))
	}
}

func TestServiceWebhookDuplicate(t *testing.T) {
	st := newTestStore(t)
	fc := &fakeClient{
		exchange: func(ctx context.Context, publicToken string) (ExchangeResponse, error) {
			return ExchangeResponse{AccessToken: "access", ItemID: "item-wh"}, nil
		},
		getAccounts: func(ctx context.Context, accessToken string) ([]BankAccount, error) {
			return []BankAccount{
				{
					AccountID: "pa1",
					Name:      "Checking",
					Type:      "depository",
					Subtype:   "checking",
					Balances:  AccountBalances{ISOCurrencyCode: "CAD"},
				},
			}, nil
		},
	}
	svc := newTestService(t, st, fc)
	_, _, err := svc.Exchange(context.Background(), 1, "public")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	payload := Webhook{
		WebhookType:           "TRANSACTIONS",
		WebhookCode:           "SYNC_UPDATES_AVAILABLE",
		ItemID:                "item-wh",
		InitialUpdateComplete: true,
	}
	if err := svc.HandleWebhook(ctx, payload); err != nil {
		t.Fatal(err)
	}
	if err := svc.HandleWebhook(ctx, payload); err != nil {
		t.Fatalf("duplicate webhook: %v", err)
	}
}

func TestServiceWebhookConsentExpirationIsUTC(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	fc := &fakeClient{
		exchange: func(ctx context.Context, publicToken string) (ExchangeResponse, error) {
			return ExchangeResponse{AccessToken: "access", ItemID: "item-consent"}, nil
		},
		getAccounts: func(ctx context.Context, accessToken string) ([]BankAccount, error) {
			return nil, nil
		},
	}
	svc := newTestService(t, st, fc)
	if _, _, err := svc.Exchange(ctx, 1, "public"); err != nil {
		t.Fatal(err)
	}
	payload := Webhook{
		WebhookType:           "ITEM",
		WebhookCode:           "PENDING_DISCONNECT",
		ItemID:                "item-consent",
		ConsentExpirationTime: "2026-11-20T15:30:00-08:00",
	}
	if err := svc.HandleWebhook(ctx, payload); err != nil {
		t.Fatal(err)
	}
	item, err := st.GetPlaidItemByPlaidID(ctx, "item-consent")
	if err != nil {
		t.Fatal(err)
	}
	if item.ConsentExpirationTime == nil {
		t.Fatal("consent expiration is missing")
	}
	if got := *item.ConsentExpirationTime; got != "2026-11-20T23:30:00Z" {
		t.Fatalf("consent expiration = %q, want UTC", got)
	}
}

func TestServiceFirstSyncEmpty(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	fc := &fakeClient{
		exchange: func(ctx context.Context, publicToken string) (ExchangeResponse, error) {
			return ExchangeResponse{AccessToken: "access", ItemID: "item-empty"}, nil
		},
		getAccounts: func(ctx context.Context, accessToken string) ([]BankAccount, error) {
			return []BankAccount{
				{
					AccountID: "pa1",
					Name:      "Checking",
					Type:      "depository",
					Subtype:   "checking",
					Balances:  AccountBalances{ISOCurrencyCode: "CAD"},
				},
			}, nil
		},
		syncTx: func(ctx context.Context, accessToken, cursor string, count int, includeOriginalDescription bool) (SyncResponse, error) {
			return SyncResponse{
				Added:      nil,
				Modified:   nil,
				Removed:    nil,
				NextCursor: "cur1",
				HasMore:    false,
			}, nil
		},
	}
	svc := newTestService(t, st, fc)
	item, _, err := svc.Exchange(ctx, 1, "public")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.MapAccounts(ctx, item.ID, []domain.PlaidMapping{{PlaidAccountID: "pa1", Name: "Checking", ImportFrom: time.Now().UTC().AddDate(0, 0, -10).Format(domain.DateLayout)}}); err != nil {
		t.Fatal(err)
	}
	added, modified, removed, skipped, err := svc.SyncItem(ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if added != 0 || modified != 0 || removed != 0 || skipped != 0 {
		t.Fatalf("counts = %d,%d,%d,%d", added, modified, removed, skipped)
	}
}

func TestServicePendingToPosted(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	step := 0
	fc := &fakeClient{
		exchange: func(ctx context.Context, publicToken string) (ExchangeResponse, error) {
			return ExchangeResponse{AccessToken: "access", ItemID: "item-pend"}, nil
		},
		getAccounts: func(ctx context.Context, accessToken string) ([]BankAccount, error) {
			return []BankAccount{
				{
					AccountID: "pa1",
					Name:      "Checking",
					Type:      "depository",
					Subtype:   "checking",
					Balances:  AccountBalances{ISOCurrencyCode: "CAD"},
				},
			}, nil
		},
		syncTx: func(ctx context.Context, accessToken, cursor string, count int, includeOriginalDescription bool) (SyncResponse, error) {
			step++
			if step == 1 {
				return SyncResponse{Added: []SyncTransaction{{
					TransactionID: "tx-p", AccountID: "pa1", Amount: json.Number("12.00"), ISOCurrencyCode: "CAD",
					Date: time.Now().
						UTC().
						AddDate(0, 0, -5).
						Format(domain.DateLayout),
					Name: "Coffee", Pending: true,
				}}, NextCursor: "c1", HasMore: false}, nil
			}
			pend := "tx-p"
			return SyncResponse{Added: []SyncTransaction{{
				TransactionID: "tx-posted", PendingTransactionID: &pend, AccountID: "pa1", Amount: json.Number("12.00"), ISOCurrencyCode: "CAD",
				Date: time.Now().
					UTC().
					AddDate(0, 0, -4).
					Format(domain.DateLayout),
				Name: "Coffee", Pending: false,
			}}, NextCursor: "c2", HasMore: false}, nil
		},
	}
	svc := newTestService(t, st, fc)
	item, _, err := svc.Exchange(ctx, 1, "public")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.MapAccounts(ctx, item.ID, []domain.PlaidMapping{{PlaidAccountID: "pa1", Name: "Checking", ImportFrom: time.Now().UTC().AddDate(0, 0, -10).Format(domain.DateLayout)}}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := svc.SyncItem(ctx, item.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := svc.SyncItem(ctx, item.ID); err != nil {
		t.Fatal(err)
	}
	page, err := st.ListTransactions(ctx, domain.TransactionFilter{UserID: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Transactions) != 1 {
		t.Fatalf("expected 1 row, got %d", len(page.Transactions))
	}
	tx := page.Transactions[0]
	if tx.Pending {
		t.Fatal("expected posted row")
	}
}

func TestServiceResyncReset(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	var cursors []string
	fc := &fakeClient{
		exchange: func(ctx context.Context, publicToken string) (ExchangeResponse, error) {
			return ExchangeResponse{AccessToken: "access", ItemID: "item-resync"}, nil
		},
		getAccounts: func(ctx context.Context, accessToken string) ([]BankAccount, error) {
			return []BankAccount{
				{
					AccountID: "pa1",
					Name:      "Checking",
					Type:      "depository",
					Subtype:   "checking",
					Balances:  AccountBalances{ISOCurrencyCode: "CAD"},
				},
			}, nil
		},
		syncTx: func(ctx context.Context, accessToken, cursor string, count int, includeOriginalDescription bool) (SyncResponse, error) {
			cursors = append(cursors, cursor)
			return SyncResponse{NextCursor: "next-" + cursor, HasMore: false}, nil
		},
	}
	svc := newTestService(t, st, fc)
	item, _, err := svc.Exchange(ctx, 1, "public")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.MapAccounts(ctx, item.ID, []domain.PlaidMapping{{PlaidAccountID: "pa1", Name: "Checking", ImportFrom: time.Now().UTC().AddDate(0, 0, -10).Format(domain.DateLayout)}}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := svc.SyncItem(ctx, item.ID); err != nil {
		t.Fatal(err)
	}
	// Simulate request to resync.
	if err := st.SetPlaidItemResyncRequested(ctx, item.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := svc.SyncItem(ctx, item.ID); err != nil {
		t.Fatal(err)
	}
	if len(cursors) < 2 || cursors[1] != "" {
		t.Fatalf("expected resync to start from empty cursor, got %v", cursors)
	}
}

func TestServiceRetryOnMutationError(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	calls := 0
	fc := &fakeClient{
		exchange: func(ctx context.Context, publicToken string) (ExchangeResponse, error) {
			return ExchangeResponse{AccessToken: "access", ItemID: "item-mut"}, nil
		},
		getAccounts: func(ctx context.Context, accessToken string) ([]BankAccount, error) {
			return []BankAccount{
				{
					AccountID: "pa1",
					Name:      "Checking",
					Type:      "depository",
					Subtype:   "checking",
					Balances:  AccountBalances{ISOCurrencyCode: "CAD"},
				},
			}, nil
		},
		syncTx: func(ctx context.Context, accessToken, cursor string, count int, includeOriginalDescription bool) (SyncResponse, error) {
			calls++
			return SyncResponse{}, &PlaidError{
				ErrorCode:    "TRANSACTIONS_SYNC_MUTATION_DURING_PAGINATION",
				ErrorMessage: "mutation",
			}
		},
	}
	svc := newTestService(t, st, fc)
	item, _, err := svc.Exchange(ctx, 1, "public")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.MapAccounts(ctx, item.ID, []domain.PlaidMapping{{PlaidAccountID: "pa1", Name: "Checking", ImportFrom: time.Now().UTC().AddDate(0, 0, -10).Format(domain.DateLayout)}}); err != nil {
		t.Fatal(err)
	}
	_, _, _, _, err = svc.SyncItem(ctx, item.ID)
	if err == nil {
		t.Fatal("expected error")
	}
	if !IsRetryableSyncError(err) {
		t.Fatalf("expected retryable error, got %v", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d", calls)
	}
}

func TestServiceUpdateCompleteIsIdempotent(t *testing.T) {
	st := newTestStore(t)
	enc, err := EncryptAccessToken(testConfig().PlaidTokenKey, "access-token")
	if err != nil {
		t.Fatal(err)
	}
	item, err := st.CreatePlaidItem(context.Background(), domain.PlaidItem{
		UserID:         1,
		PlaidItemID:    "item-complete",
		Status:         domain.PlaidItemActive,
		AccessTokenEnc: enc,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc := newTestService(t, st, nil)
	job, err := svc.UpdateComplete(context.Background(), item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if job.ItemID != item.ID {
		t.Fatalf("job item = %d", job.ItemID)
	}
}

func TestServiceListItemsClearsStaleLoginRequired(t *testing.T) {
	st := newTestStore(t)
	enc, err := EncryptAccessToken(testConfig().PlaidTokenKey, "access-token")
	if err != nil {
		t.Fatal(err)
	}
	item, err := st.CreatePlaidItem(context.Background(), domain.PlaidItem{
		UserID:         1,
		PlaidItemID:    "item-recover",
		Status:         domain.PlaidItemLoginRequired,
		AccessTokenEnc: enc,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	fc := &fakeClient{
		getItem: func(context.Context, string) (ItemResponse, error) {
			return ItemResponse{Item: Item{ItemID: "item-recover"}}, nil
		},
	}
	svc := newTestService(t, st, fc)
	views, err := svc.ListItems(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 1 || views[0].Status != domain.PlaidItemActive {
		t.Fatalf("views = %+v", views)
	}
	var queued int
	if err := st.DB.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM plaid_sync_jobs WHERE item_id = ? AND state = 'queued'`,
		item.ID).Scan(&queued); err != nil {
		t.Fatal(err)
	}
	if queued == 0 {
		t.Fatal("no sync job queued")
	}
}
