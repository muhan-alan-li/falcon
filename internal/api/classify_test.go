package api_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/muhan-alan-li/falcon/internal/api"
	"github.com/muhan-alan-li/falcon/internal/classify"
	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/domain"
)

func newClassifyHandler(t *testing.T) (*db.Store, http.Handler) {
	t.Helper()
	st, err := db.Open(t.TempDir() + "/budget.db")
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
	svc := classify.NewService(st, 0.5, nil)
	worker := classify.NewWorker(svc, 8, nil)
	return st, api.New(st, api.Options{
		DevUserEmail:  testEmail,
		AllowedEmails: testAllowedEmails,
		Classify:      worker,
	})
}

func TestGenerateLabelsRequiresFeature(t *testing.T) {
	_, h := newHandler(t)
	rec := doJSON(t, h, "POST", "/api/v1/transactions/generate-labels",
		map[string]any{"ids": []int64{1}})
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "classify_disabled" {
		t.Fatalf("want 409 classify_disabled, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestGenerateLabelsValidation(t *testing.T) {
	_, h := newClassifyHandler(t)
	if rec := doJSON(t, h, "POST", "/api/v1/transactions/generate-labels",
		map[string]any{"ids": []int64{}}); rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400 for empty ids, got %d", rec.Code)
	}
	ids := make([]int64, 1001)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	if rec := doJSON(t, h, "POST", "/api/v1/transactions/generate-labels",
		map[string]any{"ids": ids}); rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400 for too many ids, got %d", rec.Code)
	}
}

func TestGenerateLabelsChecksOwnerAndQueues(t *testing.T) {
	st, h := newClassifyHandler(t)
	acct := mustAccount(t, st, "Amex")
	own := mustTx(t, st, domain.Transaction{
		AccountID: acct.ID, PostedOn: "2026-10-01", AmountMinor: -100, Payee: "Shop",
	})

	other, err := st.CreateAccount(context.Background(), domain.Account{
		UserID: 2, Name: "Other", Type: domain.AccountCreditCard,
		Currency: "CAD", Format: domain.FormatAmexCA,
	})
	if err != nil {
		t.Fatal(err)
	}
	foreign := mustTx(t, st, domain.Transaction{
		AccountID: other.ID, PostedOn: "2026-10-01", AmountMinor: -100, Payee: "Other Shop",
	})

	rec := doJSON(t, h, "POST", "/api/v1/transactions/generate-labels",
		map[string]any{"ids": []int64{foreign.ID}})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("want 403 for a foreign id, got %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, h, "POST", "/api/v1/transactions/generate-labels",
		map[string]any{"ids": []int64{own.ID}})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("want 202, got %d %s", rec.Code, rec.Body.String())
	}
	body := decode[map[string]int](t, rec)
	if body["queued"] != 1 {
		t.Fatalf("want queued=1, got %v", body)
	}
}
