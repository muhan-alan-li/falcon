package db

import (
	"context"
	"strings"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

// TrainingRow is one labeled transaction used to build the classifier.
type TrainingRow struct {
	Payee     string
	Memo      string
	Amount    int64
	LabelName string
	LabelKind domain.LabelKind
	UpdatedAt string
}

// ListClassifyTrainingRows returns labeled rows from every user. Excluded,
// deleted, and review-pending rows are left out so the model learns from rows
// that the users accepted.
func (s *Store) ListClassifyTrainingRows(ctx context.Context) ([]TrainingRow, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT t.payee, t.memo, t.amount_minor, l.name, l.kind, t.updated_at
		FROM transactions t
		JOIN labels l ON l.id = t.label_id
		WHERE t.deleted_at IS NULL AND t.excluded = 0 AND t.needs_review = 0`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []TrainingRow{}
	for rows.Next() {
		var row TrainingRow
		if err := rows.Scan(
			&row.Payee, &row.Memo, &row.Amount,
			&row.LabelName, &row.LabelKind, &row.UpdatedAt,
		); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, row)
	}
	return out, mapErr(rows.Err())
}

// ClassifyTarget is a transaction that the classifier may label.
type ClassifyTarget struct {
	ID     int64
	Payee  string
	Memo   string
	Amount int64
}

// ListClassifyTargets returns the unlabeled target rows owned by one user.
// Ownership is checked in SQL, so a job cannot read another user's transaction.
func (s *Store) ListClassifyTargets(
	ctx context.Context,
	userID int64,
	ids []int64,
) ([]ClassifyTarget, error) {
	if userID <= 0 || len(ids) == 0 {
		return nil, nil
	}
	placeholders := make([]string, len(ids))
	args := make([]any, 0, len(ids)+1)
	for i, id := range ids {
		placeholders[i] = "?"
		args = append(args, id)
	}
	args = append(args, userID)
	query := `SELECT id, payee, memo, amount_minor FROM transactions
		WHERE deleted_at IS NULL AND label_id IS NULL AND id IN (` + strings.Join(placeholders, ",") + `)
		AND account_id IN (SELECT id FROM accounts WHERE user_id = ?)`
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []ClassifyTarget{}
	for rows.Next() {
		var target ClassifyTarget
		if err := rows.Scan(&target.ID, &target.Payee, &target.Memo, &target.Amount); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, target)
	}
	return out, mapErr(rows.Err())
}

// LabelUpdate sets one label on one transaction.
type LabelUpdate struct {
	ID      int64
	LabelID int64
}

// SetTransactionLabels sets labels in one transaction. Callers pass unlabeled
// rows, so a label set by a user is not replaced. Both the row and the new
// label must belong to the user.
func (s *Store) SetTransactionLabels(
	ctx context.Context,
	userID int64,
	updates []LabelUpdate,
) (int, error) {
	if len(updates) == 0 {
		return 0, nil
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, mapErr(err)
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `
		UPDATE transactions SET label_id = ?, updated_at = ?
		WHERE id = ?
		  AND account_id IN (SELECT id FROM accounts WHERE user_id = ?)
		  AND ? IN (SELECT id FROM labels WHERE user_id = ?)`)
	if err != nil {
		return 0, mapErr(err)
	}
	defer stmt.Close()
	now := parseNow().Format(timeLayout)
	changed := 0
	for _, update := range updates {
		res, err := stmt.ExecContext(
			ctx,
			update.LabelID,
			now,
			update.ID,
			userID,
			update.LabelID,
			userID,
		)
		if err != nil {
			return 0, mapErr(err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, err
		}
		changed += int(n)
	}
	if err := tx.Commit(); err != nil {
		return 0, mapErr(err)
	}
	return changed, nil
}

// ListTransactionIDsByImport returns the ids written by one import. The PDF
// path uses it because that import runs in a child process.
func (s *Store) ListTransactionIDsByImport(ctx context.Context, importID int64) ([]int64, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT id FROM transactions WHERE source_import_id = ? AND deleted_at IS NULL`,
		importID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, mapErr(err)
		}
		ids = append(ids, id)
	}
	return ids, mapErr(rows.Err())
}
