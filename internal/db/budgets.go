package db

import (
	"context"
	"fmt"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

// ListBudgets returns the budgets of one user. A zero userID returns all.
func (s *Store) ListBudgets(ctx context.Context, userID int64) ([]domain.Budget, error) {
	query := `
		SELECT b.label_id, l.name, b.amount_minor, b.updated_at
		FROM budgets b
		JOIN labels l ON l.id = b.label_id`
	args := []any{}
	if userID > 0 {
		query += ` WHERE l.user_id = ?`
		args = append(args, userID)
	}
	query += ` ORDER BY l.name`
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Budget{}
	for rows.Next() {
		var (
			b       domain.Budget
			updated string
		)
		if err := rows.Scan(&b.LabelID, &b.LabelName, &b.AmountMinor, &updated); err != nil {
			return nil, mapErr(err)
		}
		b.UpdatedAt, err = parseTime(updated)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, mapErr(rows.Err())
}

func (s *Store) SetBudget(ctx context.Context, labelID, amountMinor int64) (domain.Budget, error) {
	if amountMinor < 0 {
		return domain.Budget{}, domain.Invalid(
			"amount_minor",
			"budget must be zero or more",
		)
	}
	label, err := s.GetLabel(ctx, labelID)
	if err != nil {
		return domain.Budget{}, err
	}
	if label.Kind != domain.LabelKindOut {
		return domain.Budget{}, domain.Invalid("label_id", "budget needs a money out label")
	}
	updated := parseNow()
	_, err = s.DB.ExecContext(ctx, `
		INSERT INTO budgets (label_id, amount_minor, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(label_id) DO UPDATE SET
			amount_minor = excluded.amount_minor,
			updated_at = excluded.updated_at`,
		labelID, amountMinor, updated.Format(timeLayout))
	if err != nil {
		return domain.Budget{}, mapErr(err)
	}
	return domain.Budget{
		LabelID:     label.ID,
		LabelName:   label.Name,
		AmountMinor: amountMinor,
		UpdatedAt:   updated,
	}, nil
}

func (s *Store) DeleteBudget(ctx context.Context, labelID int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM budgets WHERE label_id = ?`, labelID)
	return mapErr(err)
}

// ReplaceBudgets sets or clears many budgets in one transaction.
// A nil amount clears the budget.
func (s *Store) ReplaceBudgets(ctx context.Context, amounts map[int64]*int64) error {
	for labelID, amount := range amounts {
		if amount != nil && *amount < 0 {
			return domain.Invalid("amount_minor", "budget must be zero or more")
		}
		label, err := s.GetLabel(ctx, labelID)
		if err != nil {
			return fmt.Errorf("label %d: %w", labelID, err)
		}
		if label.Kind != domain.LabelKindOut {
			return domain.Invalid("label_id", "budget needs a money out label")
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return mapErr(err)
	}
	defer tx.Rollback()
	now := parseNow().Format(timeLayout)
	for labelID, amount := range amounts {
		if amount == nil {
			if _, err := tx.ExecContext(ctx, `DELETE FROM budgets WHERE label_id = ?`, labelID); err != nil {
				return mapErr(err)
			}
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO budgets (label_id, amount_minor, updated_at)
			VALUES (?, ?, ?)
			ON CONFLICT(label_id) DO UPDATE SET
				amount_minor = excluded.amount_minor,
				updated_at = excluded.updated_at`,
			labelID, *amount, now); err != nil {
			return mapErr(err)
		}
	}
	return mapErr(tx.Commit())
}
