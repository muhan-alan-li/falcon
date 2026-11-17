package db

import (
	"context"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

func (s *Store) CreateAccount(ctx context.Context, a domain.Account) (domain.Account, error) {
	if a.SpaceID <= 0 {
		return domain.Account{}, domain.Invalid("space_id", "space is required")
	}
	if _, err := s.GetSpaceByID(ctx, a.SpaceID); err != nil {
		return domain.Account{}, domain.Invalid("space_id", "space does not exist")
	}
	if err := domain.ValidateAccount(&a); err != nil {
		return domain.Account{}, err
	}
	a.CreatedAt = parseNow()
	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO accounts (space_id, name, type, currency, format, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		a.SpaceID, a.Name, string(a.Type), a.Currency, a.Format, a.CreatedAt.UTC().Format(timeLayout))
	if err != nil {
		return domain.Account{}, mapErr(err)
	}
	a.ID, err = res.LastInsertId()
	if err != nil {
		return domain.Account{}, err
	}
	return a, nil
}

func (s *Store) GetAccount(ctx context.Context, id int64) (domain.Account, error) {
	return scanAccount(s.DB.QueryRowContext(ctx,
		`SELECT id, space_id, name, type, currency, format, created_at
		 FROM accounts WHERE id = ?`, id))
}

// GetAccountByName returns one account by name in one space.
// A zero spaceID searches every space and fails on a duplicate name.
func (s *Store) GetAccountByName(ctx context.Context, spaceID int64, name string) (domain.Account, error) {
	query := `SELECT id, space_id, name, type, currency, format, created_at
		FROM accounts WHERE name = ?`
	args := []any{name}
	if spaceID > 0 {
		query += ` AND space_id = ?`
		args = append(args, spaceID)
	}
	rows, err := s.DB.QueryContext(ctx, query+` ORDER BY id`, args...)
	if err != nil {
		return domain.Account{}, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Account{}
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return domain.Account{}, err
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return domain.Account{}, mapErr(err)
	}
	if len(out) == 0 {
		return domain.Account{}, domain.ErrNotFound
	}
	if len(out) > 1 {
		return domain.Account{}, domain.Invalid("account",
			"the account name exists in more than one space; set the space")
	}
	return out[0], nil
}

// ListAccounts returns the accounts of one space. A zero spaceID returns all.
func (s *Store) ListAccounts(ctx context.Context, spaceID int64) ([]domain.Account, error) {
	query := `SELECT id, space_id, name, type, currency, format, created_at FROM accounts`
	args := []any{}
	if spaceID > 0 {
		query += ` WHERE space_id = ?`
		args = append(args, spaceID)
	}
	rows, err := s.DB.QueryContext(ctx, query+` ORDER BY name`, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Account{}
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, mapErr(rows.Err())
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanAccount(row rowScanner) (domain.Account, error) {
	var (
		a       domain.Account
		typ     string
		created string
	)
	err := row.Scan(&a.ID, &a.SpaceID, &a.Name, &typ, &a.Currency, &a.Format, &created)
	if err != nil {
		return domain.Account{}, mapErr(err)
	}
	a.Type = domain.AccountType(typ)
	a.CreatedAt, err = parseTime(created)
	if err != nil {
		return domain.Account{}, err
	}
	return a, nil
}
