package db

import (
	"context"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

const accountPlaidLinked = `EXISTS(
	SELECT 1 FROM plaid_accounts pa
	WHERE pa.account_id = accounts.id
)`

func (s *Store) CreateAccount(ctx context.Context, a domain.Account) (domain.Account, error) {
	if a.UserID <= 0 {
		return domain.Account{}, domain.Invalid("user_id", "user is required")
	}
	if _, err := s.GetUser(ctx, a.UserID); err != nil {
		return domain.Account{}, domain.Invalid("user_id", "user does not exist")
	}
	if err := domain.ValidateAccount(&a); err != nil {
		return domain.Account{}, err
	}
	a.CreatedAt = parseNow()
	res, err := s.DB.ExecContext(
		ctx,
		`INSERT INTO accounts (user_id, name, type, currency, format, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		a.UserID,
		a.Name,
		string(a.Type),
		a.Currency,
		a.Format,
		a.CreatedAt.UTC().Format(timeLayout),
	)
	if err != nil {
		return domain.Account{}, mapErr(err)
	}
	a.ID, err = res.LastInsertId()
	if err != nil {
		return domain.Account{}, err
	}
	a.PlaidLinked = false
	return a, nil
}

func (s *Store) GetAccount(ctx context.Context, id int64) (domain.Account, error) {
	return scanAccount(s.DB.QueryRowContext(
		ctx,
		`SELECT id, user_id, name, type, currency, format, `+accountPlaidLinked+` AS plaid_linked, created_at
		 FROM accounts WHERE id = ?`,
		id,
	))
}

// RenameAccount changes the name of one account.
func (s *Store) RenameAccount(
	ctx context.Context,
	id int64,
	name string,
) (domain.Account, error) {
	name, err := domain.ValidateAccountName(name)
	if err != nil {
		return domain.Account{}, err
	}
	res, err := s.DB.ExecContext(
		ctx,
		`UPDATE accounts SET name = ? WHERE id = ?`,
		name,
		id,
	)
	if err != nil {
		return domain.Account{}, mapErr(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return domain.Account{}, err
	}
	if n == 0 {
		return domain.Account{}, domain.ErrNotFound
	}
	return s.GetAccount(ctx, id)
}

// GetAccountByName returns one account by name for one user.
// A zero userID searches every user and fails on a duplicate name.
func (s *Store) GetAccountByName(
	ctx context.Context,
	userID int64,
	name string,
) (domain.Account, error) {
	query := `SELECT id, user_id, name, type, currency, format, ` + accountPlaidLinked + ` AS plaid_linked, created_at
		FROM accounts WHERE name = ?`
	args := []any{name}
	if userID > 0 {
		query += ` AND user_id = ?`
		args = append(args, userID)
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
			"the account name exists for more than one user; set the user")
	}
	return out[0], nil
}

// ListAccounts returns the accounts of one user. A zero userID returns all.
func (s *Store) ListAccounts(ctx context.Context, userID int64) ([]domain.Account, error) {
	query := `SELECT id, user_id, name, type, currency, format, ` + accountPlaidLinked + ` AS plaid_linked, created_at FROM accounts`
	args := []any{}
	if userID > 0 {
		query += ` WHERE user_id = ?`
		args = append(args, userID)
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
		a           domain.Account
		typ         string
		plaidLinked int
		created     string
	)
	err := row.Scan(
		&a.ID,
		&a.UserID,
		&a.Name,
		&typ,
		&a.Currency,
		&a.Format,
		&plaidLinked,
		&created,
	)
	if err != nil {
		return domain.Account{}, mapErr(err)
	}
	a.Type = domain.AccountType(typ)
	a.PlaidLinked = plaidLinked != 0
	a.CreatedAt, err = parseTime(created)
	if err != nil {
		return domain.Account{}, err
	}
	return a, nil
}
