package db

import (
	"context"
	"time"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

const timeLayout = time.RFC3339

func parseNow() time.Time { return time.Now().UTC().Truncate(time.Second) }

func (s *Store) CreateLabel(ctx context.Context, userID int64, name string) (domain.Label, error) {
	return s.CreateLabelWithKind(ctx, userID, name, domain.LabelKindOut)
}

// CreateLabelWithKind adds a label to one money direction. An empty kind means
// money out, so older clients keep their behaviour.
func (s *Store) CreateLabelWithKind(
	ctx context.Context,
	userID int64,
	name string,
	kind domain.LabelKind,
) (domain.Label, error) {
	if userID <= 0 {
		return domain.Label{}, domain.Invalid("user_id", "user is required")
	}
	if _, err := s.GetUser(ctx, userID); err != nil {
		return domain.Label{}, domain.Invalid("user_id", "user does not exist")
	}
	if kind == "" {
		kind = domain.LabelKindOut
	}
	if !kind.Valid() {
		return domain.Label{}, domain.Invalid("kind", "kind must be out or in")
	}
	name, err := domain.ValidateLabelName(name)
	if err != nil {
		return domain.Label{}, err
	}
	created := parseNow()
	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO labels (user_id, name, kind, created_at) VALUES (?, ?, ?, ?)`,
		userID, name, kind, created.Format(timeLayout))
	if err != nil {
		return domain.Label{}, mapErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.Label{}, err
	}
	return domain.Label{
		ID: id, UserID: userID, Name: name, Kind: kind, CreatedAt: created,
	}, nil
}

func (s *Store) GetLabel(ctx context.Context, id int64) (domain.Label, error) {
	var (
		l       domain.Label
		created string
	)
	err := s.DB.QueryRowContext(ctx,
		`SELECT id, user_id, name, kind, created_at FROM labels WHERE id = ?`, id).
		Scan(&l.ID, &l.UserID, &l.Name, &l.Kind, &created)
	if err != nil {
		return domain.Label{}, mapErr(err)
	}
	l.CreatedAt, err = parseTime(created)
	return l, err
}

// ListLabels returns the labels of one user. A zero userID returns all.
func (s *Store) ListLabels(ctx context.Context, userID int64) ([]domain.LabelWithCount, error) {
	query := `
		SELECT l.id, l.user_id, l.name, l.kind, l.created_at, COUNT(t.id)
		FROM labels l
		LEFT JOIN transactions t ON t.label_id = l.id AND t.deleted_at IS NULL`
	args := []any{}
	if userID > 0 {
		query += ` WHERE l.user_id = ?`
		args = append(args, userID)
	}
	query += ` GROUP BY l.id ORDER BY l.name`
	rows, err := s.DB.QueryContext(ctx, query, args...)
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
		if err := rows.Scan(&l.ID, &l.UserID, &l.Name, &l.Kind, &created, &l.TransactionCount); err != nil {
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
