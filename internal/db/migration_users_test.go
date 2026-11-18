package db_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/muhan-alan-li/falcon/db/migrations"
	"github.com/muhan-alan-li/falcon/internal/db"
)

func TestMigration0007MovesSpacesToUsers(t *testing.T) {
	st, err := db.Open(filepath.Join(t.TempDir(), "budget.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()

	if _, err := st.DB.ExecContext(ctx, `
		CREATE TABLE schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at TEXT NOT NULL
		)`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"0001_init.sql",
		"0002_budgets.sql",
		"0003_formats.sql",
		"0004_spaces.sql",
		"0005_plaid.sql",
		"0006_review.sql",
	} {
		body, err := migrations.FS.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		tx, err := st.DB.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx, string(body)); err != nil {
			tx.Rollback()
			t.Fatalf("%s: %v", name, err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`,
			name, db.Now()); err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := st.DB.ExecContext(ctx, `
		INSERT INTO users (id, name, created_at) VALUES
			(1, 'Alex', '2026-01-01T00:00:00Z'),
			(2, 'Sam', '2026-01-01T00:00:00Z');
		INSERT INTO spaces (id, kind, name, created_at) VALUES
			(1, 'personal', 'Alex', '2026-01-01T00:00:00Z'),
			(2, 'personal', 'Sam', '2026-01-01T00:00:00Z'),
			(3, 'shared', 'Shared', '2026-01-01T00:00:00Z');
		INSERT INTO space_members (space_id, user_id) VALUES
			(1, 1), (2, 2), (3, 1), (3, 2);
		INSERT INTO accounts (id, space_id, name, type, currency, format, created_at) VALUES
			(1, 1, 'Amex', 'credit_card', 'CAD', '', '2026-01-01T00:00:00Z'),
			(2, 3, 'Amex', 'credit_card', 'CAD', '', '2026-01-01T00:00:00Z'),
			(3, 3, 'House', 'chequing', 'CAD', '', '2026-01-01T00:00:00Z');
		INSERT INTO labels (id, space_id, name, created_at) VALUES
			(1, 1, 'Food', '2026-01-01T00:00:00Z'),
			(2, 3, 'Food', '2026-01-01T00:00:00Z'),
			(3, 3, 'Travel', '2026-01-01T00:00:00Z');
		INSERT INTO budgets (label_id, amount_minor, updated_at) VALUES
			(1, 1000, '2026-01-01T00:00:00Z'),
			(2, 2000, '2026-02-01T00:00:00Z'),
			(3, 3000, '2026-03-01T00:00:00Z');
		INSERT INTO transactions
			(id, account_id, posted_on, amount_minor, currency, payee, memo, label_id,
			 excluded, created_at, updated_at)
		VALUES
			(1, 1, '2026-10-01', -100, 'CAD', 'A', '', 1, 0, '2026-10-01T00:00:00Z', '2026-10-01T00:00:00Z'),
			(2, 2, '2026-10-02', -200, 'CAD', 'B', '', 2, 0, '2026-10-02T00:00:00Z', '2026-10-02T00:00:00Z'),
			(3, 3, '2026-10-03', -300, 'CAD', 'C', '', 3, 0, '2026-10-03T00:00:00Z', '2026-10-03T00:00:00Z');`); err != nil {
		t.Fatal(err)
	}

	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	var spaces int
	if err := st.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name IN ('spaces', 'space_members')`).Scan(&spaces); err != nil {
		t.Fatal(err)
	}
	if spaces != 0 {
		t.Fatalf("space tables still exist: %d", spaces)
	}

	var accountRows int
	if err := st.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM accounts WHERE user_id = 1`).Scan(&accountRows); err != nil {
		t.Fatal(err)
	}
	if accountRows != 3 {
		t.Fatalf("user 1 accounts = %d, want 3", accountRows)
	}
	var sharedName string
	if err := st.DB.QueryRowContext(ctx,
		`SELECT name FROM accounts WHERE id = 2`).Scan(&sharedName); err != nil {
		t.Fatal(err)
	}
	if sharedName != "Amex (2)" {
		t.Fatalf("duplicate shared account = %q, want Amex (2)", sharedName)
	}

	var labelCount int
	if err := st.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM labels WHERE user_id = 1`).Scan(&labelCount); err != nil {
		t.Fatal(err)
	}
	if labelCount != 2 {
		t.Fatalf("user 1 labels = %d, want 2", labelCount)
	}
	var amount int64
	if err := st.DB.QueryRowContext(ctx,
		`SELECT amount_minor FROM budgets WHERE label_id = 1`).Scan(&amount); err != nil {
		t.Fatal(err)
	}
	if amount != 2000 {
		t.Fatalf("merged budget = %d, want 2000", amount)
	}
	var labelID int64
	if err := st.DB.QueryRowContext(ctx,
		`SELECT label_id FROM transactions WHERE id = 2`).Scan(&labelID); err != nil {
		t.Fatal(err)
	}
	if labelID != 1 {
		t.Fatalf("merged label id = %d, want 1", labelID)
	}

	rows, err := st.DB.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if rows.Next() {
		t.Fatal("foreign key check failed")
	}
	if err := rows.Err(); err != nil && err != sql.ErrNoRows {
		t.Fatal(err)
	}
}
