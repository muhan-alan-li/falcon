package db_test

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/muhan-alan-li/falcon/db/migrations"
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
	_, err := st.CreateAccount(ctx, domain.Account{
		UserID: testUserID(t, st), Name: "Manual", Type: domain.AccountChequing,
		Currency: "CAD",
	})
	if err != nil {
		t.Fatalf("manual account: %v", err)
	}
	_, err = st.CreateAccount(ctx, domain.Account{
		UserID: testUserID(t, st), Name: "Bad", Type: domain.AccountCreditCard,
		Currency: "CAD", Format: "unknown",
	})
	if !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("want validation error, got %v", err)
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
	patch := domain.TransactionPatch{Reviewed: &reviewed}
	if _, err := st.UpdateTransaction(ctx, first.ID, patch); err != nil {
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
	id, _, err := st.CreateImport(ctx, imp, txs)
	if err != nil {
		t.Fatal(err)
	}
	got, err := st.FindImportBySHAForAccount(ctx, acct.ID, "abc")
	if err != nil || got.ID != id || got.RowCount != 1 {
		t.Fatalf("unexpected import: %+v %v", got, err)
	}
	if got.Format != domain.FormatAmexCA {
		t.Fatalf("import format = %q; want %q", got.Format, domain.FormatAmexCA)
	}
	_, _, err = st.CreateImport(ctx, imp, txs)
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("want conflict, got %v", err)
	}
}

// TestImportSameHashInAnotherAccount proves that two accounts can import the
// same file. The hash is unique per account, not for the whole database.
func TestImportSameHashInAnotherAccount(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	first := mustAccount(t, st, "Amex")
	second := mustAccount(t, st, "Visa")
	mk := func(acct domain.Account) (domain.Import, []domain.Transaction) {
		return domain.Import{
			AccountID: acct.ID, FileName: "a.csv", StoredPath: "imports/a.csv",
			SHA256: "abc", Format: domain.FormatAmexCA, ImportedAt: time.Now().UTC(),
		}, []domain.Transaction{{
			AccountID: acct.ID, PostedOn: "2026-10-28", AmountMinor: -1000,
			Currency: "CAD", Payee: "Store",
		}}
	}
	impA, txA := mk(first)
	if _, _, err := st.CreateImport(ctx, impA, txA); err != nil {
		t.Fatal(err)
	}
	impB, txB := mk(second)
	if _, _, err := st.CreateImport(ctx, impB, txB); err != nil {
		t.Fatalf("second account must accept the same file: %v", err)
	}
	gotA, err := st.FindImportBySHAForAccount(ctx, first.ID, "abc")
	if err != nil || gotA.AccountID != first.ID {
		t.Fatalf("first import: %+v %v", gotA, err)
	}
	gotB, err := st.FindImportBySHAForAccount(ctx, second.ID, "abc")
	if err != nil || gotB.AccountID != second.ID {
		t.Fatalf("second import: %+v %v", gotB, err)
	}
	// A third account has no import of this file.
	third := mustAccount(t, st, "Mastercard")
	if _, err := st.FindImportBySHAForAccount(ctx, third.ID, "abc"); !errors.Is(
		err,
		domain.ErrNotFound,
	) {
		t.Fatalf("third account: want ErrNotFound, got %v", err)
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

// TestMigrationRebuildsImportsPerAccount proves the upgrade path for 0008: a
// database with the old global unique hash keeps its rows, then accepts the
// same file in a second account.
func TestMigrationRebuildsImportsPerAccount(t *testing.T) {
	ctx := context.Background()
	st, err := db.Open(filepath.Join(t.TempDir(), "budget.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	// Build the schema as it existed before 0008.
	if _, err := st.DB.ExecContext(ctx, `CREATE TABLE schema_migrations (
		version TEXT PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	names, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	applied := 0
	for _, e := range names {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") || e.Name() >= "0008" {
			continue
		}
		body, err := migrations.FS.ReadFile(e.Name())
		if err != nil {
			t.Fatal(err)
		}
		if err := st.ApplyScript(ctx, string(body)); err != nil {
			t.Fatalf("%s: %v", e.Name(), err)
		}
		if _, err := st.DB.ExecContext(ctx,
			`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`,
			e.Name(), "2026-01-01T00:00:00Z"); err != nil {
			t.Fatal(err)
		}
		applied++
	}
	if applied != 7 {
		t.Fatalf("applied %d migrations, want 7", applied)
	}

	// One import row under the old schema.
	for _, q := range []string{
		`INSERT INTO users (id, name, created_at) VALUES (1, 'Alex', '2026-01-01T00:00:00Z')`,
		`INSERT INTO accounts (id, user_id, name, type, currency, format, created_at)
		 VALUES (1, 1, 'Amex', 'credit_card', 'CAD', 'amex_ca', '2026-01-01T00:00:00Z')`,
		`INSERT INTO accounts (id, user_id, name, type, currency, format, created_at)
		 VALUES (2, 1, 'Visa', 'credit_card', 'CAD', 'amex_ca', '2026-01-01T00:00:00Z')`,
		`INSERT INTO imports (id, account_id, file_name, stored_path, sha256,
		                      period_start, period_end, row_count, imported_at, format)
		 VALUES (7, 1, 'a.csv', 'imports/1/abc-a.csv', 'abc', NULL, NULL, 3,
		         '2026-01-01T00:00:00Z', 'amex_ca')`,
	} {
		if _, err := st.DB.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}

	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	got, err := st.GetImport(ctx, 7)
	if err != nil {
		t.Fatalf("the row must survive the rebuild: %v", err)
	}
	if got.SHA256 != "abc" || got.RowCount != 3 || got.AccountID != 1 ||
		got.Format != domain.FormatAmexCA {
		t.Fatalf("rebuilt row = %+v", got)
	}
	if _, err := st.DB.ExecContext(ctx, `PRAGMA foreign_key_check`); err != nil {
		t.Fatalf("foreign keys: %v", err)
	}

	// The same hash in another account is accepted now.
	imp := domain.Import{
		AccountID: 2, FileName: "a.csv", StoredPath: "imports/2/abc-a.csv",
		SHA256: "abc", Format: domain.FormatAmexCA, ImportedAt: time.Now().UTC(),
	}
	if _, _, err := st.CreateImport(ctx, imp, nil); err != nil {
		t.Fatalf("second account must accept the same file: %v", err)
	}
	// The same hash in the same account is still a conflict.
	dup := imp
	dup.AccountID = 1
	dup.StoredPath = "imports/1/abc-a.csv"
	if _, _, err := st.CreateImport(ctx, dup, nil); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("want a conflict in the same account, got %v", err)
	}
}
