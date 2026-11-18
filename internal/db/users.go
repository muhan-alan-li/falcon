package db

import (
	"context"
	"errors"
	"strings"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

// UserByEmail returns the user of one verified email.
func (s *Store) UserByEmail(ctx context.Context, email string) (domain.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var u domain.User
	err := s.DB.QueryRowContext(ctx, `
		SELECT u.id, u.name
		FROM users u
		JOIN user_emails e ON e.user_id = u.id
		WHERE e.email = ?`, email).Scan(&u.ID, &u.Name)
	if err != nil {
		return domain.User{}, mapErr(err)
	}
	u.Email = email
	return u, nil
}

// EnsureUser returns the user of an email. If the email is new, EnsureUser
// creates the user and the email.
func (s *Store) EnsureUser(ctx context.Context, email string) (domain.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return domain.User{}, domain.Invalid("email", "email is required")
	}
	u, err := s.UserByEmail(ctx, email)
	if err == nil {
		return u, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return domain.User{}, err
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return domain.User{}, mapErr(err)
	}
	defer tx.Rollback()
	now := parseNow().Format(timeLayout)

	name := email
	if at := strings.Index(email, "@"); at > 0 {
		name = email[:at]
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO users (name, created_at) VALUES (?, ?)`, name, now)
	if err != nil {
		return domain.User{}, mapErr(err)
	}
	userID, err := res.LastInsertId()
	if err != nil {
		return domain.User{}, err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO user_emails (email, user_id, created_at) VALUES (?, ?, ?)`,
		email, userID, now); err != nil {
		return domain.User{}, mapErr(err)
	}
	if err := tx.Commit(); err != nil {
		return domain.User{}, mapErr(err)
	}
	return domain.User{ID: userID, Name: name, Email: email}, nil
}

// GetUser returns one user by id.
func (s *Store) GetUser(ctx context.Context, userID int64) (domain.User, error) {
	var u domain.User
	err := s.DB.QueryRowContext(ctx,
		`SELECT id, name FROM users WHERE id = ?`, userID).Scan(&u.ID, &u.Name)
	if err != nil {
		return domain.User{}, mapErr(err)
	}
	return u, nil
}

// ListUsers returns every user. Any signed-in user can view all users.
func (s *Store) ListUsers(ctx context.Context) ([]domain.User, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name FROM users ORDER BY id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.User{}
	for rows.Next() {
		var u domain.User
		if err := rows.Scan(&u.ID, &u.Name); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, u)
	}
	return out, mapErr(rows.Err())
}

// FindUserByName returns one user by name. A duplicate name is an error.
func (s *Store) FindUserByName(ctx context.Context, name string) (domain.User, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT id, name FROM users WHERE name = ? COLLATE NOCASE ORDER BY id`,
		strings.TrimSpace(name))
	if err != nil {
		return domain.User{}, mapErr(err)
	}
	defer rows.Close()
	out := []domain.User{}
	for rows.Next() {
		var u domain.User
		if err := rows.Scan(&u.ID, &u.Name); err != nil {
			return domain.User{}, mapErr(err)
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return domain.User{}, mapErr(err)
	}
	if len(out) == 0 {
		return domain.User{}, domain.ErrNotFound
	}
	if len(out) > 1 {
		return domain.User{}, domain.Invalid("user", "the user name is not unique")
	}
	return out[0], nil
}

// UserForAccount returns the owner of one account.
func (s *Store) UserForAccount(ctx context.Context, accountID int64) (int64, error) {
	var userID int64
	err := s.DB.QueryRowContext(ctx,
		`SELECT user_id FROM accounts WHERE id = ?`, accountID).Scan(&userID)
	if err != nil {
		return 0, mapErr(err)
	}
	return userID, nil
}

// UserForLabel returns the owner of one label.
func (s *Store) UserForLabel(ctx context.Context, labelID int64) (int64, error) {
	var userID int64
	err := s.DB.QueryRowContext(ctx,
		`SELECT user_id FROM labels WHERE id = ?`, labelID).Scan(&userID)
	if err != nil {
		return 0, mapErr(err)
	}
	return userID, nil
}

// UserForTransaction returns the owner of the account of one transaction.
func (s *Store) UserForTransaction(ctx context.Context, transactionID int64) (int64, error) {
	var userID int64
	err := s.DB.QueryRowContext(ctx, `
		SELECT a.user_id
		FROM transactions t
		JOIN accounts a ON a.id = t.account_id
		WHERE t.id = ?`, transactionID).Scan(&userID)
	if err != nil {
		return 0, mapErr(err)
	}
	return userID, nil
}

// UserForPlaidItem returns the owner of one Plaid Item.
func (s *Store) UserForPlaidItem(ctx context.Context, itemID int64) (int64, error) {
	var userID int64
	err := s.DB.QueryRowContext(ctx,
		`SELECT user_id FROM plaid_items WHERE id = ?`, itemID).Scan(&userID)
	if err != nil {
		return 0, mapErr(err)
	}
	return userID, nil
}
