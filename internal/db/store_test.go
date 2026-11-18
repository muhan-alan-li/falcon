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

const testSeed = `
INSERT INTO users (id, name, created_at) VALUES
    (1, 'Alex', '2026-01-01T00:00:00Z'),
    (2, 'Sam', '2026-01-01T00:00:00Z');
INSERT INTO user_emails (email, user_id, created_at) VALUES
    ('alex.work@example.com', 1, '2026-01-01T00:00:00Z'),
    ('alex.other@example.com', 1, '2026-01-01T00:00:00Z'),
    ('sam@example.com', 2, '2026-01-01T00:00:00Z');
`

const testEmail = "alex.work@example.com"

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
	if err := st.ApplyScript(context.Background(), testSeed); err != nil {
		t.Fatal(err)
	}
	return st
}

// testUserID returns the first test user.
func testUserID(t *testing.T, st *db.Store) int64 {
	t.Helper()
	user, err := st.UserByEmail(context.Background(), testEmail)
	if err != nil {
		t.Fatal(err)
	}
	return user.ID
}

func mustAccount(t *testing.T, st *db.Store, name string) domain.Account {
	t.Helper()
	a, err := st.CreateAccount(context.Background(), domain.Account{
		UserID: testUserID(t, st),
		Name:   name, Type: domain.AccountCreditCard, Currency: "CAD",
		Format: domain.FormatAmexCA,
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
	userID := testUserID(t, st)
	_, err := st.CreateAccount(context.Background(), domain.Account{
		UserID: userID, Name: "amex", Type: domain.AccountSavings, Currency: "CAD",
		Format: domain.FormatAmexCA,
	})
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("want conflict, got %v", err)
	}
	a, err := st.GetAccountByName(context.Background(), userID, "AMEX")
	if err != nil || a.Name != "Amex" {
		t.Fatalf("lookup failed: %v %v", a, err)
	}
}

func TestAccountFormatIsValidatedAndStored(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	acct := mustAccount(t, st, "Amex")
	if acct.Format != domain.FormatAmexCA {
		t.Fatalf("format = %q; want %q", acct.Format, domain.FormatAmexCA)
	}
	for _, format := range []string{"", "unknown"} {
		_, err := st.CreateAccount(ctx, domain.Account{
			UserID: testUserID(t, st),
			Name:   "Bad " + format, Type: domain.AccountCreditCard, Currency: "CAD",
			Format: format,
		})
		if !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("format %q: want validation error, got %v", format, err)
		}
	}
}

func TestLabelsAreCaseInsensitiveUniqueAndDeleteKeepsRows(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	acct := mustAccount(t, st, "Amex")
	userID := testUserID(t, st)
	label, err := st.CreateLabel(ctx, userID, "Food")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateLabel(ctx, userID, "food"); !errors.Is(err, domain.ErrConflict) {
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

func TestTransactionsStartUnreviewedAndFilter(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	acct := mustAccount(t, st, "Amex")
	first, err := st.CreateTransaction(ctx, domain.Transaction{
		AccountID: acct.ID, PostedOn: "2026-10-01", AmountMinor: -1000, Payee: "Coffee",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateTransaction(ctx, domain.Transaction{
		AccountID: acct.ID, PostedOn: "2026-10-02", AmountMinor: -2000, Payee: "Lunch",
	}); err != nil {
		t.Fatal(err)
	}

	unreviewed := false
	page, err := st.ListTransactions(ctx, domain.TransactionFilter{Reviewed: &unreviewed})
	if err != nil {
		t.Fatal(err)
	}
	if page.TotalCount != 2 || page.Transactions[0].Reviewed {
		t.Fatalf("new rows must be unreviewed: %+v", page)
	}

	reviewed := true
	if _, err := st.UpdateTransaction(ctx, first.ID, domain.TransactionPatch{Reviewed: &reviewed}); err != nil {
		t.Fatal(err)
	}
	page, err = st.ListTransactions(ctx, domain.TransactionFilter{Reviewed: &unreviewed})
	if err != nil {
		t.Fatal(err)
	}
	if page.TotalCount != 1 {
		t.Fatalf("unreviewed count = %d, want 1", page.TotalCount)
	}
	page, err = st.ListTransactions(ctx, domain.TransactionFilter{Reviewed: &reviewed})
	if err != nil {
		t.Fatal(err)
	}
	if page.TotalCount != 1 || !page.Transactions[0].Reviewed {
		t.Fatalf("reviewed rows: %+v", page)
	}
}

func TestMigration0006AddsReviewed(t *testing.T) {
	st := newStore(t)
	var n int
	if err := st.DB.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM pragma_table_info('transactions') WHERE name = 'reviewed'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("reviewed column count = %d, want 1", n)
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
		SHA256: "abc", Format: domain.FormatAmexCA, ImportedAt: time.Now().UTC(),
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
	if got.Format != domain.FormatAmexCA {
		t.Fatalf("import format = %q; want %q", got.Format, domain.FormatAmexCA)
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

func TestUsersKeepDataApart(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	user, err := st.UserByEmail(ctx, testEmail)
	if err != nil {
		t.Fatal(err)
	}
	other, err := st.FindUserByName(ctx, "Sam")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateAccount(ctx, domain.Account{
		UserID: user.ID, Name: "Amex", Type: domain.AccountCreditCard,
		Currency: "CAD", Format: domain.FormatAmexCA,
	}); err != nil {
		t.Fatal(err)
	}
	samAccount, err := st.CreateAccount(ctx, domain.Account{
		UserID: other.ID, Name: "Amex", Type: domain.AccountCreditCard,
		Currency: "CAD", Format: domain.FormatAmexCA,
	})
	if err != nil {
		t.Fatalf("a duplicate name for another user must pass: %v", err)
	}
	if _, err := st.CreateLabel(ctx, user.ID, "Food"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateLabel(ctx, other.ID, "Food"); err != nil {
		t.Fatalf("a duplicate label for another user must pass: %v", err)
	}
	accounts, err := st.ListAccounts(ctx, other.ID)
	if err != nil || len(accounts) != 1 {
		t.Fatalf("unexpected accounts: %+v %v", accounts, err)
	}
	if _, err := st.CreateTransaction(ctx, domain.Transaction{
		AccountID: samAccount.ID, PostedOn: "2026-10-01", AmountMinor: -500,
		Payee: "Sam store",
	}); err != nil {
		t.Fatal(err)
	}
	page, err := st.ListTransactions(ctx, domain.TransactionFilter{UserID: user.ID})
	if err != nil || page.TotalCount != 0 {
		t.Fatalf("a user must not list foreign rows: %+v %v", page, err)
	}
	dashboard, err := st.Dashboard(ctx, user.ID, "2026-10", &samAccount.ID)
	if err != nil {
		t.Fatal(err)
	}
	if dashboard.TransactionCount != 0 || len(dashboard.Recent) != 0 {
		t.Fatalf("a dashboard must not read a foreign account: %+v", dashboard)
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
	if _, err := other.ListAccounts(context.Background(), 0); err != nil {
		t.Fatal(err)
	}
}
