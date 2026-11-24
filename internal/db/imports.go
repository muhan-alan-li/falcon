package db

import (
	"context"
	"database/sql"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

func scanImport(row rowScanner) (domain.Import, error) {
	var (
		imp                    domain.Import
		periodStart, periodEnd sql.NullString
		imported               string
	)
	err := row.Scan(&imp.ID, &imp.AccountID, &imp.FileName, &imp.StoredPath,
		&imp.SHA256, &imp.Format, &periodStart, &periodEnd, &imp.RowCount, &imported)
	if err != nil {
		return domain.Import{}, mapErr(err)
	}
	if periodStart.Valid {
		imp.PeriodStart = &periodStart.String
	}
	if periodEnd.Valid {
		imp.PeriodEnd = &periodEnd.String
	}
	imp.ImportedAt, err = parseTime(imported)
	return imp, err
}

const importColumns = `id, account_id, file_name, stored_path, sha256, format,
	period_start, period_end, row_count, imported_at`

// FindImportBySHAForAccount returns the import of one file into one account.
// The same file in another account is a different import.
func (s *Store) FindImportBySHAForAccount(
	ctx context.Context,
	accountID int64,
	sha string,
) (domain.Import, error) {
	return scanImport(s.DB.QueryRowContext(ctx,
		`SELECT `+importColumns+` FROM imports WHERE account_id = ? AND sha256 = ?`,
		accountID, sha))
}

func (s *Store) GetImport(ctx context.Context, id int64) (domain.Import, error) {
	return scanImport(s.DB.QueryRowContext(ctx,
		`SELECT `+importColumns+` FROM imports WHERE id = ?`, id))
}

// ListImports returns the imports of one user. A zero userID returns all.
func (s *Store) ListImports(ctx context.Context, userID int64) ([]domain.Import, error) {
	query := `SELECT ` + importColumns + ` FROM imports`
	args := []any{}
	if userID > 0 {
		query += ` WHERE account_id IN (SELECT id FROM accounts WHERE user_id = ?)`
		args = append(args, userID)
	}
	query += ` ORDER BY imported_at DESC, id DESC`
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Import{}
	for rows.Next() {
		imp, err := scanImport(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, imp)
	}
	return out, mapErr(rows.Err())
}

// CreateImport writes one import record and all of its rows in one transaction.
// It returns the new ids so the caller can queue them for classification.
func (s *Store) CreateImport(
	ctx context.Context,
	imp domain.Import,
	txs []domain.Transaction,
) (int64, []int64, error) {
	for i := range txs {
		if err := domain.ValidateTransaction(&txs[i]); err != nil {
			return 0, nil, err
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, nil, mapErr(err)
	}
	defer tx.Rollback()

	var linked int
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM plaid_accounts pa
		WHERE pa.account_id = ?
	)`, imp.AccountID).Scan(&linked)
	if err != nil {
		return 0, nil, mapErr(err)
	}
	if linked != 0 {
		return 0, nil, domain.ErrPlaidAccountLinked
	}

	importedAt := imp.ImportedAt
	if importedAt.IsZero() {
		importedAt = parseNow()
	}
	res, err := tx.ExecContext(ctx, `
		INSERT INTO imports (account_id, file_name, stored_path, sha256, format,
			period_start, period_end, row_count, imported_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		imp.AccountID, imp.FileName, imp.StoredPath, imp.SHA256, imp.Format,
		nullString(imp.PeriodStart), nullString(imp.PeriodEnd),
		len(txs), importedAt.UTC().Format(timeLayout))
	if err != nil {
		return 0, nil, mapErr(err)
	}
	importID, err := res.LastInsertId()
	if err != nil {
		return 0, nil, err
	}

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO transactions (account_id, external_id, posted_on, transacted_on,
			amount_minor, currency, payee, memo, label_id, excluded, deleted_at,
			source_import_id, source, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULL, 0, NULL, ?, 'csv', ?, ?)`)
	if err != nil {
		return 0, nil, mapErr(err)
	}
	defer stmt.Close()

	now := parseNow().Format(timeLayout)
	ids := make([]int64, 0, len(txs))
	for i := range txs {
		t := &txs[i]
		t.AccountID = imp.AccountID
		t.SourceImportID = &importID
		res, err := stmt.ExecContext(
			ctx,
			t.AccountID,
			nullString(t.ExternalID),
			t.PostedOn,
			nullString(t.TransactedOn),
			t.AmountMinor,
			t.Currency,
			t.Payee,
			t.Memo,
			importID,
			now,
			now,
		)
		if err != nil {
			return 0, nil, mapErr(err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return 0, nil, err
		}
		ids = append(ids, id)
	}
	if err := tx.Commit(); err != nil {
		return 0, nil, mapErr(err)
	}
	return importID, ids, nil
}

func nullString(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}
