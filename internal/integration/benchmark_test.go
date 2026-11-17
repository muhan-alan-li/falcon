package integration_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/muhan-alan-li/falcon/internal/api"
	"github.com/muhan-alan-li/falcon/internal/config"
	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/domain"
)

const benchmarkRows = 10000

// BenchmarkListTransactions100 measures one API request for 100 rows from
// a set of 10,000 transactions. This measurement covers NFR-3.
func BenchmarkListTransactions100(b *testing.B) {
	cfg := config.Config{DataDir: b.TempDir(), Addr: "127.0.0.1:0"}
	if err := cfg.EnsureDirs(); err != nil {
		b.Fatal(err)
	}
	st, err := db.Open(cfg.DBPath())
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { st.Close() })
	ctx := context.Background()
	if err := st.Migrate(ctx); err != nil {
		b.Fatal(err)
	}
	if err := st.ApplyScript(ctx, testSeed); err != nil {
		b.Fatal(err)
	}
	user, err := st.UserByEmail(ctx, testEmail)
	if err != nil {
		b.Fatal(err)
	}
	space, err := st.PersonalSpace(ctx, user.ID)
	if err != nil {
		b.Fatal(err)
	}
	account, err := st.CreateAccount(ctx, domain.Account{
		SpaceID:  space.ID,
		Name:     "Amex",
		Type:     domain.AccountCreditCard,
		Currency: "CAD",
		Format:   domain.FormatAmexCA,
	})
	if err != nil {
		b.Fatal(err)
	}
	txs := make([]domain.Transaction, benchmarkRows)
	for i := range txs {
		txs[i] = domain.Transaction{
			PostedOn:    fmt.Sprintf("2026-10-%02d", i%28+1),
			AmountMinor: int64(-100 - i),
			Currency:    "CAD",
			Payee:       fmt.Sprintf("Benchmark Payee %d", i),
			Memo:        "benchmark row",
		}
	}
	_, err = st.CreateImport(ctx, domain.Import{
		AccountID:  account.ID,
		FileName:   "benchmark.csv",
		StoredPath: "imports/benchmark.csv",
		SHA256:     strings.Repeat("a", 64),
		ImportedAt: time.Now().UTC(),
	}, txs)
	if err != nil {
		b.Fatal(err)
	}

	handler := api.New(st, api.Options{DevUserEmail: testEmail})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/transactions?limit=100", nil)

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			b.Fatalf("want 200, got %d: %s", rec.Code, rec.Body.String())
		}
	}
}
