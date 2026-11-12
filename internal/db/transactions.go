package db

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

const transactionSelect = `
	SELECT t.id, t.account_id, a.name, t.external_id, t.posted_on, t.transacted_on,
		t.amount_minor, t.currency, t.payee, t.memo, t.label_id, l.name,
		t.excluded, t.deleted_at, t.source_import_id, i.file_name,
		t.created_at, t.updated_at
	FROM transactions t
	JOIN accounts a ON a.id = t.account_id
	LEFT JOIN labels l ON l.id = t.label_id
	LEFT JOIN imports i ON i.id = t.source_import_id`

func scanTransaction(row rowScanner) (domain.Transaction, error) {
	var (
		t                      domain.Transaction
		externalID, transacted sql.NullString
		labelID                sql.NullInt64
		labelName              sql.NullString
		deletedAt              sql.NullString
		sourceImportID         sql.NullInt64
		sourceFileName         sql.NullString
		createdAt, updatedAt   string
	)
	err := row.Scan(&t.ID, &t.AccountID, &t.AccountName, &externalID, &t.PostedOn,
		&transacted, &t.AmountMinor, &t.Currency, &t.Payee, &t.Memo,
		&labelID, &labelName, &t.Excluded, &deletedAt, &sourceImportID,
		&sourceFileName, &createdAt, &updatedAt)
	if err != nil {
		return domain.Transaction{}, mapErr(err)
	}
	if externalID.Valid {
		t.ExternalID = &externalID.String
	}
	if transacted.Valid {
		t.TransactedOn = &transacted.String
	}
	if labelID.Valid {
		t.LabelID = &labelID.Int64
	}
	if labelName.Valid {
		t.LabelName = &labelName.String
	}
	if deletedAt.Valid {
		ts, err := parseTime(deletedAt.String)
		if err != nil {
			return domain.Transaction{}, err
		}
		t.DeletedAt = &ts
	}
	if sourceImportID.Valid {
		t.SourceImportID = &sourceImportID.Int64
	}
	if sourceFileName.Valid {
		t.SourceFileName = &sourceFileName.String
	}
	t.CreatedAt, err = parseTime(createdAt)
	if err != nil {
		return domain.Transaction{}, err
	}
	t.UpdatedAt, err = parseTime(updatedAt)
	if err != nil {
		return domain.Transaction{}, err
	}
	return t, nil
}

func (s *Store) GetTransaction(ctx context.Context, id int64) (domain.Transaction, error) {
	row := s.DB.QueryRowContext(ctx, transactionSelect+
		` WHERE t.id = ? AND t.deleted_at IS NULL`, id)
	return scanTransaction(row)
}

func (s *Store) CreateTransaction(ctx context.Context, t domain.Transaction) (domain.Transaction, error) {
	if err := domain.ValidateTransaction(&t); err != nil {
		return domain.Transaction{}, err
	}
	account, err := s.GetAccount(ctx, t.AccountID)
	if err != nil {
		return domain.Transaction{}, err
	}
	if t.Currency != "" && t.Currency != account.Currency {
		return domain.Transaction{}, domain.Invalid("currency",
			"currency must match the account currency")
	}
	t.Currency = account.Currency
	if t.LabelID != nil {
		if _, err := s.GetLabel(ctx, *t.LabelID); err != nil {
			return domain.Transaction{}, domain.Invalid("label_id", "label does not exist")
		}
	}
	now := parseNow().Format(timeLayout)
	res, err := s.DB.ExecContext(ctx, `
		INSERT INTO transactions (account_id, external_id, posted_on, transacted_on,
			amount_minor, currency, payee, memo, label_id, excluded, deleted_at,
			source_import_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, NULL, ?, ?)`,
		t.AccountID, nullString(t.ExternalID), t.PostedOn, nullString(t.TransactedOn),
		t.AmountMinor, t.Currency, t.Payee, t.Memo, nullInt(t.LabelID),
		boolInt(t.Excluded), now, now)
	if err != nil {
		return domain.Transaction{}, mapErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.Transaction{}, err
	}
	return s.GetTransaction(ctx, id)
}

func (s *Store) UpdateTransaction(ctx context.Context, id int64, p domain.TransactionPatch) (domain.Transaction, error) {
	if _, err := s.GetTransaction(ctx, id); err != nil {
		return domain.Transaction{}, err
	}
	sets := []string{}
	args := []any{}
	if p.PostedOn != nil {
		if err := domain.ValidateDate(*p.PostedOn, "posted_on"); err != nil {
			return domain.Transaction{}, err
		}
		sets = append(sets, "posted_on = ?")
		args = append(args, *p.PostedOn)
	}
	if p.TransactedOn != nil {
		if err := domain.ValidateDate(*p.TransactedOn, "transacted_on"); err != nil {
			return domain.Transaction{}, err
		}
		sets = append(sets, "transacted_on = ?")
		args = append(args, *p.TransactedOn)
	}
	if p.ClearTransactedOn {
		sets = append(sets, "transacted_on = NULL")
	}
	if p.AmountMinor != nil {
		sets = append(sets, "amount_minor = ?")
		args = append(args, *p.AmountMinor)
	}
	if p.Payee != nil {
		payee := strings.TrimSpace(*p.Payee)
		if payee == "" {
			return domain.Transaction{}, domain.Invalid("payee", "payee is required")
		}
		if len(payee) > domain.MaxPayee {
			return domain.Transaction{}, domain.Invalid("payee", "payee is too long")
		}
		sets = append(sets, "payee = ?")
		args = append(args, payee)
	}
	if p.Memo != nil {
		if len(*p.Memo) > domain.MaxMemo {
			return domain.Transaction{}, domain.Invalid("memo", "memo is too long")
		}
		sets = append(sets, "memo = ?")
		args = append(args, *p.Memo)
	}
	if p.LabelID != nil {
		if _, err := s.GetLabel(ctx, *p.LabelID); err != nil {
			return domain.Transaction{}, domain.Invalid("label_id", "label does not exist")
		}
		sets = append(sets, "label_id = ?")
		args = append(args, *p.LabelID)
	}
	if p.ClearLabel {
		sets = append(sets, "label_id = NULL")
	}
	if p.Excluded != nil {
		sets = append(sets, "excluded = ?")
		args = append(args, boolInt(*p.Excluded))
	}
	sets = append(sets, "updated_at = ?")
	args = append(args, parseNow().Format(timeLayout))
	args = append(args, id)
	_, err := s.DB.ExecContext(ctx,
		`UPDATE transactions SET `+strings.Join(sets, ", ")+` WHERE id = ? AND deleted_at IS NULL`,
		args...)
	if err != nil {
		return domain.Transaction{}, mapErr(err)
	}
	return s.GetTransaction(ctx, id)
}

func (s *Store) SoftDeleteTransaction(ctx context.Context, id int64) error {
	now := parseNow().Format(timeLayout)
	res, err := s.DB.ExecContext(ctx,
		`UPDATE transactions SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL`,
		now, now, id)
	if err != nil {
		return mapErr(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) SoftDeleteTransactions(ctx context.Context, ids []int64) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	placeholders := make([]string, len(ids))
	args := make([]any, 0, len(ids)+2)
	now := parseNow().Format(timeLayout)
	args = append(args, now, now)
	for i, id := range ids {
		placeholders[i] = "?"
		args = append(args, id)
	}
	query := `UPDATE transactions SET deleted_at = ?, updated_at = ?
		WHERE deleted_at IS NULL AND id IN (` + strings.Join(placeholders, ",") + `)`
	res, err := s.DB.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, mapErr(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return int(n), nil
}

func (s *Store) ListTransactions(ctx context.Context, f domain.TransactionFilter) (domain.TransactionPage, error) {
	where, args := buildWhere(f)
	page := domain.TransactionPage{
		Transactions: []domain.Transaction{},
		Limit:        f.Limit,
		Offset:       f.Offset,
	}
	err := s.DB.QueryRowContext(ctx, `
		SELECT COUNT(*),
			COALESCE(SUM(CASE WHEN t.excluded = 0 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN t.excluded = 0 THEN t.amount_minor ELSE 0 END), 0)
		FROM transactions t WHERE `+where, args...).
		Scan(&page.TotalCount, &page.IncludedCount, &page.TotalMinor)
	if err != nil {
		return domain.TransactionPage{}, mapErr(err)
	}

	query := transactionSelect + ` WHERE ` + where + ` ORDER BY ` + orderBy(f.Sort)
	queryArgs := append([]any{}, args...)
	if f.Limit > 0 {
		query += ` LIMIT ? OFFSET ?`
		queryArgs = append(queryArgs, f.Limit, f.Offset)
	}
	rows, err := s.DB.QueryContext(ctx, query, queryArgs...)
	if err != nil {
		return domain.TransactionPage{}, mapErr(err)
	}
	defer rows.Close()
	for rows.Next() {
		t, err := scanTransaction(rows)
		if err != nil {
			return domain.TransactionPage{}, err
		}
		page.Transactions = append(page.Transactions, t)
	}
	return page, mapErr(rows.Err())
}

func buildWhere(f domain.TransactionFilter) (string, []any) {
	clauses := []string{}
	args := []any{}
	if !f.IncludeDeleted {
		clauses = append(clauses, "t.deleted_at IS NULL")
	}
	if f.AccountID != nil {
		clauses = append(clauses, "t.account_id = ?")
		args = append(args, *f.AccountID)
	}
	if f.LabelID != nil {
		clauses = append(clauses, "t.label_id = ?")
		args = append(args, *f.LabelID)
	}
	if f.Unlabeled {
		clauses = append(clauses, "t.label_id IS NULL")
	}
	if f.From != "" {
		clauses = append(clauses, "t.posted_on >= ?")
		args = append(args, f.From)
	}
	if f.To != "" {
		clauses = append(clauses, "t.posted_on <= ?")
		args = append(args, f.To)
	}
	if f.Query != "" {
		clauses = append(clauses, "(t.payee LIKE ? OR t.memo LIKE ?)")
		like := "%" + f.Query + "%"
		args = append(args, like, like)
	}
	if f.Excluded != nil {
		clauses = append(clauses, "t.excluded = ?")
		args = append(args, boolInt(*f.Excluded))
	}
	if len(clauses) == 0 {
		return "1 = 1", args
	}
	return strings.Join(clauses, " AND "), args
}

func orderBy(sort string) string {
	switch sort {
	case "date_asc":
		return "t.posted_on ASC, t.id ASC"
	case "amount_desc":
		return "t.amount_minor DESC, t.id DESC"
	case "amount_asc":
		return "t.amount_minor ASC, t.id ASC"
	default:
		return "t.posted_on DESC, t.id DESC"
	}
}

func (s *Store) SpendByLabel(ctx context.Context, month string, accountID *int64) (domain.SpendReport, error) {
	if err := domain.ValidateMonth(month); err != nil {
		return domain.SpendReport{}, err
	}
	start, _ := time.Parse(domain.MonthLayout, month)
	end := start.AddDate(0, 1, 0)
	query := `
		SELECT t.label_id, COALESCE(l.name, 'Unlabeled'),
			COALESCE(SUM(-t.amount_minor), 0), COUNT(*)
		FROM transactions t
		LEFT JOIN labels l ON l.id = t.label_id
		WHERE t.deleted_at IS NULL AND t.excluded = 0
			AND t.posted_on >= ? AND t.posted_on < ?`
	args := []any{start.Format(domain.DateLayout), end.Format(domain.DateLayout)}
	if accountID != nil {
		query += ` AND t.account_id = ?`
		args = append(args, *accountID)
	}
	query += ` GROUP BY t.label_id ORDER BY SUM(-t.amount_minor) DESC, 2 ASC`
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return domain.SpendReport{}, mapErr(err)
	}
	defer rows.Close()
	report := domain.SpendReport{Month: month, Rows: []domain.SpendRow{}}
	for rows.Next() {
		var (
			labelID sql.NullInt64
			row     domain.SpendRow
		)
		if err := rows.Scan(&labelID, &row.LabelName, &row.SpendMinor, &row.TransactionCount); err != nil {
			return domain.SpendReport{}, mapErr(err)
		}
		if labelID.Valid {
			row.LabelID = &labelID.Int64
		}
		report.TotalSpendMinor += row.SpendMinor
		report.Rows = append(report.Rows, row)
	}
	return report, mapErr(rows.Err())
}

func nullInt(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
