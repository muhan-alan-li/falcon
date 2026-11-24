package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

const transactionSelect = `
	SELECT t.id, t.account_id, a.name, t.external_id, t.posted_on, t.transacted_on,
		t.amount_minor, t.currency, t.payee, t.memo, t.label_id, l.name,
		t.excluded, t.deleted_at, t.deleted_by, t.source, t.pending,
		t.reviewed, t.original_amount_minor, t.original_currency, t.fx_rate,
		t.needs_review, t.review_reason, t.user_edited_fields,
		t.source_import_id, i.file_name, t.created_at, t.updated_at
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
		origAmount             sql.NullInt64
		sourceImportID         sql.NullInt64
		sourceFileName         sql.NullString
		createdAt, updatedAt   string
		pending, reviewed      int
		needsReview            int
	)
	err := row.Scan(&t.ID, &t.AccountID, &t.AccountName, &externalID, &t.PostedOn,
		&transacted, &t.AmountMinor, &t.Currency, &t.Payee, &t.Memo,
		&labelID, &labelName, &t.Excluded, &deletedAt, &t.DeletedBy, &t.Source, &pending,
		&reviewed, &origAmount, &t.OriginalCurrency, &t.FxRate,
		&needsReview, &t.ReviewReason, &t.UserEditedFields,
		&sourceImportID, &sourceFileName, &createdAt, &updatedAt)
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
	if origAmount.Valid {
		v := origAmount.Int64
		t.OriginalAmountMinor = &v
	}
	if sourceImportID.Valid {
		t.SourceImportID = &sourceImportID.Int64
	}
	if sourceFileName.Valid {
		t.SourceFileName = &sourceFileName.String
	}
	t.Pending = pending != 0
	t.Reviewed = reviewed != 0
	t.NeedsReview = needsReview != 0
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

func (s *Store) CreateTransaction(
	ctx context.Context,
	t domain.Transaction,
) (domain.Transaction, error) {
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
		label, err := s.GetLabel(ctx, *t.LabelID)
		if err != nil {
			return domain.Transaction{}, domain.Invalid(
				"label_id",
				"label does not exist",
			)
		}
		if label.UserID != account.UserID {
			return domain.Transaction{}, domain.Invalid("label_id",
				"label belongs to another user")
		}
	}
	now := parseNow().Format(timeLayout)
	res, err := s.DB.ExecContext(ctx, `
		INSERT INTO transactions (account_id, external_id, posted_on, transacted_on,
			amount_minor, currency, payee, memo, label_id, excluded, deleted_at,
			source_import_id, source, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, NULL, 'manual', ?, ?)`,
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

func (s *Store) UpdateTransaction(
	ctx context.Context,
	id int64,
	p domain.TransactionPatch,
) (domain.Transaction, error) {
	current, err := s.GetTransaction(ctx, id)
	if err != nil {
		return domain.Transaction{}, err
	}
	account, err := s.GetAccount(ctx, current.AccountID)
	if err != nil {
		return domain.Transaction{}, err
	}
	sets := []string{}
	args := []any{}
	edited := current.UserEditedFields
	if p.AccountID != nil && *p.AccountID != current.AccountID {
		if current.Source == "plaid" {
			return domain.Transaction{}, fmt.Errorf(
				"%w: cannot change account for a plaid transaction",
				domain.ErrConflict,
			)
		}
		next, err := s.GetAccount(ctx, *p.AccountID)
		if err != nil {
			return domain.Transaction{}, domain.Invalid(
				"account_id",
				"account does not exist",
			)
		}
		if next.UserID != account.UserID {
			return domain.Transaction{}, domain.Invalid("account_id",
				"account belongs to another user")
		}
		account = next
		sets = append(sets, "account_id = ?", "currency = ?")
		args = append(args, account.ID, account.Currency)
	}
	if p.PostedOn != nil {
		if err := domain.ValidateDate(*p.PostedOn, "posted_on"); err != nil {
			return domain.Transaction{}, err
		}
		if *p.PostedOn != current.PostedOn {
			sets = append(sets, "posted_on = ?")
			args = append(args, *p.PostedOn)
			if current.Source == "plaid" {
				edited = addEditedField(edited, "posted_on")
			}
		}
	}
	if p.TransactedOn != nil {
		if err := domain.ValidateDate(*p.TransactedOn, "transacted_on"); err != nil {
			return domain.Transaction{}, err
		}
		cur := ""
		if current.TransactedOn != nil {
			cur = *current.TransactedOn
		}
		if *p.TransactedOn != cur {
			sets = append(sets, "transacted_on = ?")
			args = append(args, *p.TransactedOn)
			if current.Source == "plaid" {
				edited = addEditedField(edited, "transacted_on")
			}
		}
	}
	if p.ClearTransactedOn {
		sets = append(sets, "transacted_on = NULL")
		if current.Source == "plaid" && current.TransactedOn != nil {
			edited = addEditedField(edited, "transacted_on")
		}
	}
	if p.AmountMinor != nil {
		if *p.AmountMinor != current.AmountMinor {
			sets = append(sets, "amount_minor = ?")
			args = append(args, *p.AmountMinor)
			if current.Source == "plaid" {
				edited = addEditedField(edited, "amount_minor")
			}
		}
	}
	if p.Payee != nil {
		payee := strings.TrimSpace(*p.Payee)
		if payee == "" {
			return domain.Transaction{}, domain.Invalid("payee", "payee is required")
		}
		if len(payee) > domain.MaxPayee {
			return domain.Transaction{}, domain.Invalid("payee", "payee is too long")
		}
		if payee != current.Payee {
			sets = append(sets, "payee = ?")
			args = append(args, payee)
			if current.Source == "plaid" {
				edited = addEditedField(edited, "payee")
			}
		}
	}
	if p.Memo != nil {
		if len(*p.Memo) > domain.MaxMemo {
			return domain.Transaction{}, domain.Invalid("memo", "memo is too long")
		}
		if *p.Memo != current.Memo {
			sets = append(sets, "memo = ?")
			args = append(args, *p.Memo)
			if current.Source == "plaid" {
				edited = addEditedField(edited, "memo")
			}
		}
	}
	if p.LabelID != nil {
		label, err := s.GetLabel(ctx, *p.LabelID)
		if err != nil {
			return domain.Transaction{}, domain.Invalid(
				"label_id",
				"label does not exist",
			)
		}
		if label.UserID != account.UserID {
			return domain.Transaction{}, domain.Invalid("label_id",
				"label belongs to another user")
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
	if p.Reviewed != nil {
		sets = append(sets, "reviewed = ?")
		args = append(args, boolInt(*p.Reviewed))
	}
	if current.Source == "plaid" && edited != current.UserEditedFields {
		sets = append(sets, "user_edited_fields = ?")
		args = append(args, edited)
	}
	sets = append(sets, "updated_at = ?")
	args = append(args, parseNow().Format(timeLayout))
	args = append(args, id)
	_, err = s.DB.ExecContext(
		ctx,
		`UPDATE transactions SET `+strings.Join(
			sets,
			", ",
		)+` WHERE id = ? AND deleted_at IS NULL`,
		args...)
	if err != nil {
		return domain.Transaction{}, mapErr(err)
	}
	return s.GetTransaction(ctx, id)
}

func addEditedField(fields, name string) string {
	for _, f := range strings.Split(fields, ",") {
		if f == name {
			return fields
		}
	}
	if fields == "" {
		return name
	}
	return fields + "," + name
}

func hasEditedField(fields, name string) bool {
	if fields == "" {
		return false
	}
	for _, f := range strings.Split(fields, ",") {
		if f == name {
			return true
		}
	}
	return false
}

func (s *Store) SoftDeleteTransaction(ctx context.Context, id int64) error {
	now := parseNow().Format(timeLayout)
	res, err := s.DB.ExecContext(
		ctx,
		`UPDATE transactions SET deleted_at = ?, deleted_by = 'user', updated_at = ? WHERE id = ? AND deleted_at IS NULL`,
		now,
		now,
		id,
	)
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
	query := `UPDATE transactions SET deleted_at = ?, deleted_by = 'user', updated_at = ?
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

func (s *Store) ListTransactions(
	ctx context.Context,
	f domain.TransactionFilter,
) (domain.TransactionPage, error) {
	where, args := buildWhere(f)
	page := domain.TransactionPage{
		Transactions: []domain.Transaction{},
		Limit:        f.Limit,
		Offset:       f.Offset,
	}
	err := s.DB.QueryRowContext(ctx, `
		SELECT COUNT(*),
			COALESCE(SUM(CASE WHEN t.excluded = 0 AND t.needs_review = 0 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN t.excluded = 0 AND t.needs_review = 0 THEN t.amount_minor ELSE 0 END), 0)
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
	if f.UserID > 0 {
		clauses = append(
			clauses,
			"EXISTS (SELECT 1 FROM accounts a2 WHERE a2.id = t.account_id AND a2.user_id = ?)",
		)
		args = append(args, f.UserID)
	}
	if f.AccountID != nil {
		clauses = append(clauses, "t.account_id = ?")
		args = append(args, *f.AccountID)
	}
	if f.LabelID != nil {
		clauses = append(clauses, "t.label_id = ?")
		args = append(args, *f.LabelID)
	}
	switch f.Direction {
	case domain.LabelKindIn:
		clauses = append(clauses, "t.amount_minor > 0")
	case domain.LabelKindOut:
		clauses = append(clauses, "t.amount_minor < 0")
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
	if f.Pending != nil {
		clauses = append(clauses, "t.pending = ?")
		args = append(args, boolInt(*f.Pending))
	}
	if f.NeedsReview != nil {
		clauses = append(clauses, "t.needs_review = ?")
		args = append(args, boolInt(*f.NeedsReview))
	}
	if f.Reviewed != nil {
		clauses = append(clauses, "t.reviewed = ?")
		args = append(args, boolInt(*f.Reviewed))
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
