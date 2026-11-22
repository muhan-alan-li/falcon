package sync

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/muhan-alan-li/falcon/internal/config"
	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/domain"
	"github.com/muhan-alan-li/falcon/internal/plaid"
)

const testSeed = `
INSERT INTO users (id, name, created_at) VALUES (1, 'Alex', '2026-01-01T00:00:00Z');
INSERT INTO user_emails (email, user_id, created_at) VALUES ('alex@example.com', 1, '2026-01-01T00:00:00Z');
`

type fakeClient struct {
	exchange func(context.Context, string) (plaid.ExchangeResponse, error)
	getItem  func(context.Context, string) (plaid.ItemResponse, error)
	getInst  func(context.Context, string) (plaid.Institution, error)
	getAccts func(context.Context, string) ([]plaid.BankAccount, error)
	syncTx   func(context.Context, string, string, int, bool) (plaid.SyncResponse, error)
}

func (f *fakeClient) CreateLinkToken(
	ctx context.Context,
	req plaid.LinkTokenRequest,
) (plaid.LinkTokenResponse, error) {
	return plaid.LinkTokenResponse{
		LinkToken:  "link",
		Expiration: time.Now().Add(time.Hour),
	}, nil
}

func (f *fakeClient) ExchangePublicToken(
	ctx context.Context,
	publicToken string,
) (plaid.ExchangeResponse, error) {
	if f.exchange != nil {
		return f.exchange(ctx, publicToken)
	}
	return plaid.ExchangeResponse{}, errors.New("not implemented")
}

func (f *fakeClient) GetItem(ctx context.Context, accessToken string) (plaid.ItemResponse, error) {
	if f.getItem != nil {
		return f.getItem(ctx, accessToken)
	}
	return plaid.ItemResponse{Item: plaid.Item{ItemID: "item-1", InstitutionID: "ins_1"}}, nil
}

func (f *fakeClient) GetInstitution(
	ctx context.Context,
	institutionID string,
) (plaid.Institution, error) {
	if f.getInst != nil {
		return f.getInst(ctx, institutionID)
	}
	return plaid.Institution{InstitutionID: institutionID, Name: "Test Bank"}, nil
}

func (f *fakeClient) GetAccounts(
	ctx context.Context,
	accessToken string,
) ([]plaid.BankAccount, error) {
	if f.getAccts != nil {
		return f.getAccts(ctx, accessToken)
	}
	return nil, nil
}

func (f *fakeClient) SyncTransactions(
	ctx context.Context,
	accessToken, cursor string,
	count int,
	includeOriginalDescription bool,
) (plaid.SyncResponse, error) {
	if f.syncTx != nil {
		return f.syncTx(ctx, accessToken, cursor, count, includeOriginalDescription)
	}
	return plaid.SyncResponse{NextCursor: "next", HasMore: false}, nil
}
func (f *fakeClient) RemoveItem(ctx context.Context, accessToken string) error { return nil }

func (f *fakeClient) CreateUpdateLinkToken(
	ctx context.Context,
	accessToken, userID string,
) (plaid.LinkTokenResponse, error) {
	return plaid.LinkTokenResponse{LinkToken: "u", Expiration: time.Now().Add(time.Hour)}, nil
}

func (f *fakeClient) GetWebhookVerificationKey(
	ctx context.Context,
	keyID string,
) (ecdsa.PublicKey, error) {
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

func TestWorkerRetriesMutationError(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	fc := &fakeClient{
		exchange: func(ctx context.Context, publicToken string) (plaid.ExchangeResponse, error) {
			return plaid.ExchangeResponse{AccessToken: "access", ItemID: "item-w"}, nil
		},
		getAccts: func(ctx context.Context, accessToken string) ([]plaid.BankAccount, error) {
			return []plaid.BankAccount{
				{
					AccountID: "pa1",
					Name:      "Checking",
					Type:      "depository",
					Subtype:   "checking",
					Balances:  plaid.AccountBalances{ISOCurrencyCode: "CAD"},
				},
			}, nil
		},
		syncTx: func(ctx context.Context, accessToken, cursor string, count int, includeOriginalDescription bool) (plaid.SyncResponse, error) {
			return plaid.SyncResponse{}, &plaid.PlaidError{
				ErrorCode:    "TRANSACTIONS_SYNC_MUTATION_DURING_PAGINATION",
				ErrorMessage: "mutation",
			}
		},
	}
	svc, err := plaid.NewService(st, testConfig())
	if err != nil {
		t.Fatal(err)
	}
	svc.Client = fc
	svc.Webhook = plaid.NewWebhookVerifier(fc)
	svc.Wake = func() {}

	item, _, err := svc.Exchange(ctx, 1, "public")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.MapAccounts(ctx, item.ID, []domain.PlaidMapping{{PlaidAccountID: "pa1", Name: "Checking", ImportFrom: time.Now().UTC().AddDate(0, 0, -10).Format(domain.DateLayout)}}); err != nil {
		t.Fatal(err)
	}

	// Make queued job due now.
	_, _ = st.DB.ExecContext(
		ctx,
		`UPDATE plaid_sync_jobs SET run_after = ? WHERE item_id = ?`,
		time.Now().UTC().Add(-time.Minute).Format(time.RFC3339),
		item.ID,
	)

	w := NewWorker(svc, st, 10*time.Millisecond)
	w.logf = func(string, ...any) {}
	w.drain(ctx)

	// The job should be failed and a retry queued for later.
	var failedCount, queuedCount int
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM plaid_sync_jobs WHERE item_id = ? AND state = 'failed'`, item.ID).Scan(&failedCount); err != nil {
		t.Fatal(err)
	}
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM plaid_sync_jobs WHERE item_id = ? AND state = 'queued'`, item.ID).Scan(&queuedCount); err != nil {
		t.Fatal(err)
	}
	if failedCount == 0 || queuedCount == 0 {
		t.Fatalf(
			"expected failed and queued retry jobs, failed=%d queued=%d",
			failedCount,
			queuedCount,
		)
	}
}
