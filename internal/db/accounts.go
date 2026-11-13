package db

import (
	"context"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

func (s *Store) CreateAccount(ctx context.Context, a domain.Account) (domain.Account, error) {
	if err := domain.ValidateAccount(&a); err != nil {
		return domain.Account{}, err
	}
	a.CreatedAt = parseNow()
	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO accounts (name, type, currency, format, created_at) VALUES (?, ?, ?, ?, ?)`,
		a.Name, string(a.Type), a.Currency, a.Format, a.CreatedAt.UTC().Format(timeLayout))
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
		`SELECT id, name, type, currency, format, created_at FROM accounts WHERE id = ?`, id))
}

func (s *Store) GetAccountByName(ctx context.Context, name string) (domain.Account, error) {
	return scanAccount(s.DB.QueryRowContext(ctx,
		`SELECT id, name, type, currency, format, created_at FROM accounts WHERE name = ?`,
		name))
}

func (s *Store) ListAccounts(ctx context.Context) ([]domain.Account, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT id, name, type, currency, format, created_at FROM accounts ORDER BY name`)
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
	err := row.Scan(&a.ID, &a.Name, &typ, &a.Currency, &a.Format, &created)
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
