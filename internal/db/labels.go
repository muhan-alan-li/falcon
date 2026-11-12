package db

import (
	"context"
	"time"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

const timeLayout = time.RFC3339

func parseNow() time.Time { return time.Now().UTC().Truncate(time.Second) }

func (s *Store) CreateLabel(ctx context.Context, name string) (domain.Label, error) {
	name, err := domain.ValidateLabelName(name)
	if err != nil {
		return domain.Label{}, err
	}
	created := parseNow()
	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO labels (name, created_at) VALUES (?, ?)`,
		name, created.Format(timeLayout))
	if err != nil {
		return domain.Label{}, mapErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.Label{}, err
	}
	return domain.Label{ID: id, Name: name, CreatedAt: created}, nil
}

func (s *Store) GetLabel(ctx context.Context, id int64) (domain.Label, error) {
	var (
		l       domain.Label
		created string
	)
	err := s.DB.QueryRowContext(ctx,
		`SELECT id, name, created_at FROM labels WHERE id = ?`, id).
		Scan(&l.ID, &l.Name, &created)
	if err != nil {
		return domain.Label{}, mapErr(err)
	}
	l.CreatedAt, err = parseTime(created)
	return l, err
}

func (s *Store) ListLabels(ctx context.Context) ([]domain.LabelWithCount, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT l.id, l.name, l.created_at, COUNT(t.id)
		FROM labels l
		LEFT JOIN transactions t ON t.label_id = l.id AND t.deleted_at IS NULL
		GROUP BY l.id
		ORDER BY l.name`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.LabelWithCount{}
	for rows.Next() {
		var (
			l       domain.LabelWithCount
			created string
		)
		if err := rows.Scan(&l.ID, &l.Name, &created, &l.TransactionCount); err != nil {
			return nil, mapErr(err)
		}
		l.CreatedAt, err = parseTime(created)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, mapErr(rows.Err())
}

func (s *Store) RenameLabel(ctx context.Context, id int64, name string) (domain.Label, error) {
	name, err := domain.ValidateLabelName(name)
	if err != nil {
		return domain.Label{}, err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE labels SET name = ? WHERE id = ?`, name, id)
	if err != nil {
		return domain.Label{}, mapErr(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return domain.Label{}, err
	}
	if n == 0 {
		return domain.Label{}, domain.ErrNotFound
	}
	return s.GetLabel(ctx, id)
}

func (s *Store) DeleteLabel(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM labels WHERE id = ?`, id)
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
