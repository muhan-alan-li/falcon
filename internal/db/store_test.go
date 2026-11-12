package db_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/domain"
)

func newStore(t *testing.T) *db.Store {
	t.Helper()
	st, err := db.Open(filepath.Join(t.TempDir(), "budget.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return st
}

func mustAccount(t *testing.T, st *db.Store, name string) domain.Account {
	t.Helper()
	a, err := st.CreateAccount(context.Background(), domain.Account{
		Name: name, Type: domain.AccountCreditCard, Currency: "CAD",
	})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestMigrateIsIdempotent(t *testing.T) {
	st := newStore(t)
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestAccountsAreCaseInsensitiveUnique(t *testing.T) {
	st := newStore(t)
	mustAccount(t, st, "Amex")
	_, err := st.CreateAccount(context.Background(), domain.Account{
		Name: "amex", Type: domain.AccountSavings, Currency: "CAD",
	})
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("want conflict, got %v", err)
	}
	a, err := st.GetAccountByName(context.Background(), "AMEX")
	if err != nil || a.Name != "Amex" {
		t.Fatalf("lookup failed: %v %v", a, err)
	}
}

func TestLabelsAreCaseInsensitiveUniqueAndDeleteKeepsRows(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	acct := mustAccount(t, st, "Amex")
	label, err := st.CreateLabel(ctx, "Food")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateLabel(ctx, "food"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("want conflict, got %v", err)
	}
	tx, err := st.CreateTransaction(ctx, domain.Transaction{
		AccountID: acct.ID, PostedOn: "2026-10-28", AmountMinor: -1000,
		Payee: "Store", LabelID: &label.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if tx.Currency != "CAD" {
		t.Fatalf("currency not inherited: %q", tx.Currency)
	}
	if err := st.DeleteLabel(ctx, label.ID); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetTransaction(ctx, tx.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.LabelID != nil {
		t.Fatalf("label was not cleared: %v", got.LabelID)
	}
}

func TestListTotalsExcludeExcludedRows(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	acct := mustAccount(t, st, "Amex")
	for _, in := range []struct {
		amount   int64
		excluded bool
	}{{-1000, false}, {-2000, true}, {500, false}} {
		_, err := st.CreateTransaction(ctx, domain.Transaction{
			AccountID: acct.ID, PostedOn: "2026-10-28", AmountMinor: in.amount,
			Payee: "Row", Excluded: in.excluded,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	page, err := st.ListTransactions(ctx, domain.TransactionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if page.TotalCount != 3 || page.IncludedCount != 2 || page.TotalMinor != -500 {
		t.Fatalf("unexpected totals: %+v", page)
	}
	if len(page.Transactions) != 3 {
		t.Fatalf("unexpected rows: %d", len(page.Transactions))
	}
}

func TestImportAndDuplicateHash(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	acct := mustAccount(t, st, "Amex")
	imp := domain.Import{
		AccountID: acct.ID, FileName: "a.csv", StoredPath: "imports/a.csv",
		SHA256: "abc", ImportedAt: time.Now().UTC(),
	}
	txs := []domain.Transaction{{
		AccountID: acct.ID, PostedOn: "2026-10-28", AmountMinor: -1000,
		Currency: "CAD", Payee: "Store",
	}}
	id, err := st.CreateImport(ctx, imp, txs)
	if err != nil {
		t.Fatal(err)
	}
	got, err := st.FindImportBySHA(ctx, "abc")
	if err != nil || got.ID != id || got.RowCount != 1 {
		t.Fatalf("unexpected import: %+v %v", got, err)
	}
	_, err = st.CreateImport(ctx, imp, txs)
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("want conflict, got %v", err)
	}
}

func TestSoftDeleteAndBulkDelete(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	acct := mustAccount(t, st, "Amex")
	var ids []int64
	for i := 0; i < 3; i++ {
		tx, err := st.CreateTransaction(ctx, domain.Transaction{
			AccountID: acct.ID, PostedOn: "2026-10-28", AmountMinor: -100,
			Payee: "Row",
		})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, tx.ID)
	}
	if err := st.SoftDeleteTransaction(ctx, ids[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetTransaction(ctx, ids[0]); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("want not found, got %v", err)
	}
	n, err := st.SoftDeleteTransactions(ctx, ids)
	if err != nil || n != 2 {
		t.Fatalf("want 2 deleted, got %d %v", n, err)
	}
	page, err := st.ListTransactions(ctx, domain.TransactionFilter{IncludeDeleted: true})
	if err != nil {
		t.Fatal(err)
	}
	if page.TotalCount != 3 {
		t.Fatalf("want 3 rows, got %d", page.TotalCount)
	}
}

func TestSpendByLabel(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	acct := mustAccount(t, st, "Amex")
	food, err := st.CreateLabel(ctx, "Food")
	if err != nil {
		t.Fatal(err)
	}
	rows := []struct {
		date   string
		amount int64
		label  *int64
	}{
		{"2026-10-01", -1000, &food.ID},
		{"2026-10-02", -500, &food.ID},
		{"2026-10-03", 200, &food.ID}, // refund offsets spend
		{"2026-10-04", -300, nil},
		{"2026-11-01", -999, &food.ID}, // other month
	}
	for _, r := range rows {
		_, err := st.CreateTransaction(ctx, domain.Transaction{
			AccountID: acct.ID, PostedOn: r.date, AmountMinor: r.amount,
			Payee: "Row", LabelID: r.label,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	report, err := st.SpendByLabel(ctx, "2026-10", nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.TotalSpendMinor != 1600 {
		t.Fatalf("want 1600, got %d", report.TotalSpendMinor)
	}
	if len(report.Rows) != 2 {
		t.Fatalf("want 2 rows, got %d", len(report.Rows))
	}
}

func TestBackupWritesFile(t *testing.T) {
	st := newStore(t)
	out := filepath.Join(t.TempDir(), "backup.db")
	if err := st.Backup(context.Background(), out); err != nil {
		t.Fatal(err)
	}
	other, err := db.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if _, err := other.ListAccounts(context.Background()); err != nil {
		t.Fatal(err)
	}
}
