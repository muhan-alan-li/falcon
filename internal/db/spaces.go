package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

const spaceSelect = `SELECT s.id, s.kind, s.name FROM spaces s`

func scanSpace(row rowScanner) (domain.Space, error) {
	var (
		sp   domain.Space
		kind string
	)
	if err := row.Scan(&sp.ID, &kind, &sp.Name); err != nil {
		return domain.Space{}, mapErr(err)
	}
	sp.Kind = domain.SpaceKind(kind)
	return sp, nil
}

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
// creates the user, a personal space, and membership in every shared space.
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

	spaceName, err := uniqueSpaceName(ctx, tx, name, email)
	if err != nil {
		return domain.User{}, err
	}
	res, err = tx.ExecContext(ctx,
		`INSERT INTO spaces (kind, name, created_at) VALUES ('personal', ?, ?)`,
		spaceName, now)
	if err != nil {
		return domain.User{}, mapErr(err)
	}
	spaceID, err := res.LastInsertId()
	if err != nil {
		return domain.User{}, err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO space_members (space_id, user_id) VALUES (?, ?)`,
		spaceID, userID); err != nil {
		return domain.User{}, mapErr(err)
	}

	rows, err := tx.QueryContext(ctx, `SELECT id FROM spaces WHERE kind = 'shared'`)
	if err != nil {
		return domain.User{}, mapErr(err)
	}
	shared := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return domain.User{}, mapErr(err)
		}
		shared = append(shared, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return domain.User{}, mapErr(err)
	}
	rows.Close()
	for _, id := range shared {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO space_members (space_id, user_id) VALUES (?, ?)`,
			id, userID); err != nil {
			return domain.User{}, mapErr(err)
		}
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

// uniqueSpaceName returns a free space name. It tries the user name, then
// the email, then the user name with a number.
func uniqueSpaceName(ctx context.Context, tx *sql.Tx, name, email string) (string, error) {
	candidates := []string{}
	if name != "" {
		candidates = append(candidates, name)
	}
	candidates = append(candidates, email)
	for i := 2; i < 100; i++ {
		candidates = append(candidates, fmt.Sprintf("%s %d", name, i))
	}
	for _, candidate := range candidates {
		var count int
		err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM spaces WHERE name = ?`, candidate).Scan(&count)
		if err != nil {
			return "", mapErr(err)
		}
		if count == 0 {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("cannot find a free space name")
}

// ListSpaces returns the spaces of one user. Personal spaces come first.
func (s *Store) ListSpaces(ctx context.Context, userID int64) ([]domain.Space, error) {
	rows, err := s.DB.QueryContext(ctx, spaceSelect+`
		JOIN space_members m ON m.space_id = s.id
		WHERE m.user_id = ?
		ORDER BY s.kind, s.name`, userID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Space{}
	for rows.Next() {
		sp, err := scanSpace(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, mapErr(rows.Err())
}

// GetSpace returns one space if the user is a member. A space of another
// user returns ErrNotFound.
func (s *Store) GetSpace(ctx context.Context, userID, spaceID int64) (domain.Space, error) {
	return scanSpace(s.DB.QueryRowContext(ctx, spaceSelect+`
		JOIN space_members m ON m.space_id = s.id
		WHERE m.user_id = ? AND s.id = ?`, userID, spaceID))
}

// GetSpaceByID returns one space without a membership check.
func (s *Store) GetSpaceByID(ctx context.Context, spaceID int64) (domain.Space, error) {
	return scanSpace(s.DB.QueryRowContext(ctx, spaceSelect+` WHERE s.id = ?`, spaceID))
}

// PersonalSpace returns the personal space of one user.
func (s *Store) PersonalSpace(ctx context.Context, userID int64) (domain.Space, error) {
	return scanSpace(s.DB.QueryRowContext(ctx, spaceSelect+`
		JOIN space_members m ON m.space_id = s.id
		WHERE m.user_id = ? AND s.kind = 'personal'
		ORDER BY s.id LIMIT 1`, userID))
}

// FindSpaceByName returns one space by name. It does not check membership.
func (s *Store) FindSpaceByName(ctx context.Context, name string) (domain.Space, error) {
	return scanSpace(s.DB.QueryRowContext(ctx,
		spaceSelect+` WHERE s.name = ?`, name))
}

// SpaceForAccount returns the space of one account.
func (s *Store) SpaceForAccount(ctx context.Context, accountID int64) (int64, error) {
	var spaceID int64
	err := s.DB.QueryRowContext(ctx,
		`SELECT space_id FROM accounts WHERE id = ?`, accountID).Scan(&spaceID)
	if err != nil {
		return 0, mapErr(err)
	}
	return spaceID, nil
}

// SpaceForLabel returns the space of one label.
func (s *Store) SpaceForLabel(ctx context.Context, labelID int64) (int64, error) {
	var spaceID int64
	err := s.DB.QueryRowContext(ctx,
		`SELECT space_id FROM labels WHERE id = ?`, labelID).Scan(&spaceID)
	if err != nil {
		return 0, mapErr(err)
	}
	return spaceID, nil
}

// SpaceForTransaction returns the space of the account of one transaction.
func (s *Store) SpaceForTransaction(ctx context.Context, transactionID int64) (int64, error) {
	var spaceID int64
	err := s.DB.QueryRowContext(ctx, `
		SELECT a.space_id
		FROM transactions t
		JOIN accounts a ON a.id = t.account_id
		WHERE t.id = ?`, transactionID).Scan(&spaceID)
	if err != nil {
		return 0, mapErr(err)
	}
	return spaceID, nil
}

// ListAllSpaces returns every space. The CLI uses it, and it has no user.
func (s *Store) ListAllSpaces(ctx context.Context) ([]domain.Space, error) {
	rows, err := s.DB.QueryContext(ctx, spaceSelect+` ORDER BY s.kind, s.name`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.Space{}
	for rows.Next() {
		sp, err := scanSpace(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, mapErr(rows.Err())
}
