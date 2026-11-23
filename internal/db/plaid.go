package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

const plaidItemSelect = `
	SELECT id, user_id, plaid_item_id, institution_id, institution_name,
		access_token_enc, access_token_key_version, cursor, sync_loop_cursor, resync_requested,
		initial_update_complete, historical_update_complete, status, consent_expiration_time,
		last_synced_at, last_checked_at, last_item_check_at, last_accounts_check_at,
		last_failed_update, last_error, created_at, updated_at
	FROM plaid_items`

func scanPlaidItem(row rowScanner) (domain.PlaidItem, error) {
	var (
		it                                           domain.PlaidItem
		status                                       string
		accessToken                                  []byte
		cursor, lastError                            string
		syncLoop, consent, lastChecked, lastAccounts sql.NullString
		lastFailed, lastSynced, lastItemCheck        sql.NullString
		createdAt, updatedAt                         string
		resync, initialComplete, historicalComplete  int
	)
	err := row.Scan(
		&it.ID, &it.UserID, &it.PlaidItemID, &it.InstitutionID, &it.InstitutionName,
		&accessToken, &it.AccessTokenKeyVersion, &cursor, &syncLoop, &resync,
		&initialComplete, &historicalComplete, &status, &consent,
		&lastSynced, &lastChecked, &lastItemCheck, &lastAccounts, &lastFailed, &lastError,
		&createdAt, &updatedAt,
	)
	if err != nil {
		return domain.PlaidItem{}, mapErr(err)
	}
	it.Status = domain.PlaidItemStatus(status)
	it.AccessTokenEnc = accessToken
	it.Cursor = cursor
	it.LastError = lastError
	it.ResyncRequested = resync != 0
	it.InitialUpdateComplete = initialComplete != 0
	it.HistoricalUpdateComplete = historicalComplete != 0
	if syncLoop.Valid {
		v := syncLoop.String
		it.SyncLoopCursor = &v
	}
	if consent.Valid {
		v := consent.String
		it.ConsentExpirationTime = &v
	}
	if lastSynced.Valid {
		t, err := parseTime(lastSynced.String)
		if err != nil {
			return domain.PlaidItem{}, err
		}
		it.LastSyncedAt = &t
	}
	if lastChecked.Valid {
		v := lastChecked.String
		it.LastCheckedAt = &v
	}
	if lastItemCheck.Valid {
		v := lastItemCheck.String
		it.LastItemCheckAt = &v
	}
	if lastAccounts.Valid {
		v := lastAccounts.String
		it.LastAccountsCheckAt = &v
	}
	if lastFailed.Valid {
		v := lastFailed.String
		it.LastFailedUpdate = &v
	}
	it.CreatedAt, err = parseTime(createdAt)
	if err != nil {
		return domain.PlaidItem{}, err
	}
	it.UpdatedAt, err = parseTime(updatedAt)
	if err != nil {
		return domain.PlaidItem{}, err
	}
	return it, nil
}

func (s *Store) CreatePlaidItem(
	ctx context.Context,
	item domain.PlaidItem,
	accounts []domain.PlaidAccount,
) (domain.PlaidItem, error) {
	now := parseNow().Format(timeLayout)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return domain.PlaidItem{}, mapErr(err)
	}
	defer tx.Rollback()

	if item.Status == "" {
		item.Status = domain.PlaidItemActive
	}
	if item.AccessTokenKeyVersion == 0 {
		item.AccessTokenKeyVersion = 1
	}
	res, err := tx.ExecContext(
		ctx,
		`
		INSERT INTO plaid_items (
			user_id, plaid_item_id, institution_id, institution_name,
			access_token_enc, access_token_key_version, cursor, sync_loop_cursor, resync_requested,
			initial_update_complete, historical_update_complete, status, consent_expiration_time,
			last_synced_at, last_checked_at, last_accounts_check_at, last_failed_update, last_error,
			status_changed_at, created_at, updated_at
		 ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.UserID,
		item.PlaidItemID,
		item.InstitutionID,
		item.InstitutionName,
		item.AccessTokenEnc,
		item.AccessTokenKeyVersion,
		item.Cursor,
		nullString(item.SyncLoopCursor),
		boolInt(item.ResyncRequested),
		boolInt(item.InitialUpdateComplete),
		boolInt(item.HistoricalUpdateComplete),
		string(item.Status),
		nullString(item.ConsentExpirationTime),
		nullTime(item.LastSyncedAt),
		nullString(item.LastCheckedAt),
		nullString(item.LastAccountsCheckAt),
		nullString(item.LastFailedUpdate),
		item.LastError,
		now,
		now,
		now,
	)
	if err != nil {
		return domain.PlaidItem{}, mapErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.PlaidItem{}, err
	}
	for _, a := range accounts {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO plaid_accounts (
				plaid_account_id, item_id, account_id, name, official_name, mask,
				type, subtype, currency, supported, unsupported_reason,
				import_from, mapped_at, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			a.PlaidAccountID, id, nullInt(a.AccountID), a.Name, a.OfficialName, a.Mask,
			a.Type, a.Subtype, a.Currency, boolInt(a.Supported), a.UnsupportedReason,
			nullString(a.ImportFrom), nullTime(a.MappedAt), now, now,
		)
		if err != nil {
			return domain.PlaidItem{}, mapErr(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return domain.PlaidItem{}, mapErr(err)
	}
	return s.GetPlaidItem(ctx, id)
}

func (s *Store) GetPlaidItem(ctx context.Context, id int64) (domain.PlaidItem, error) {
	return scanPlaidItem(s.DB.QueryRowContext(ctx, plaidItemSelect+` WHERE id = ?`, id))
}

func (s *Store) GetPlaidItemByPlaidID(
	ctx context.Context,
	plaidItemID string,
) (domain.PlaidItem, error) {
	return scanPlaidItem(
		s.DB.QueryRowContext(ctx, plaidItemSelect+` WHERE plaid_item_id = ?`, plaidItemID),
	)
}

func scanPlaidAccount(row rowScanner) (domain.PlaidAccount, error) {
	var (
		a                domain.PlaidAccount
		accountID        sql.NullInt64
		importFrom       sql.NullString
		mappedAt         sql.NullString
		supported        int
		created, updated string
	)
	err := row.Scan(
		&a.PlaidAccountID, &a.ItemID, &accountID, &a.Name, &a.OfficialName, &a.Mask,
		&a.Type, &a.Subtype, &a.Currency, &supported, &a.UnsupportedReason,
		&importFrom, &mappedAt, &created, &updated,
	)
	if err != nil {
		return domain.PlaidAccount{}, mapErr(err)
	}
	if accountID.Valid {
		v := accountID.Int64
		a.AccountID = &v
	}
	a.Supported = supported != 0
	if importFrom.Valid {
		v := importFrom.String
		a.ImportFrom = &v
	}
	if mappedAt.Valid {
		t, err := parseTime(mappedAt.String)
		if err != nil {
			return domain.PlaidAccount{}, err
		}
		a.MappedAt = &t
	}
	a.CreatedAt, err = parseTime(created)
	if err != nil {
		return domain.PlaidAccount{}, err
	}
	a.UpdatedAt, err = parseTime(updated)
	if err != nil {
		return domain.PlaidAccount{}, err
	}
	return a, nil
}

const plaidAccountSelect = `
	SELECT plaid_account_id, item_id, account_id, name, official_name, mask,
		type, subtype, currency, supported, unsupported_reason,
		import_from, mapped_at, created_at, updated_at
	FROM plaid_accounts`

func (s *Store) ListPlaidAccounts(
	ctx context.Context,
	itemID int64,
) ([]domain.PlaidAccount, error) {
	rows, err := s.DB.QueryContext(
		ctx,
		plaidAccountSelect+` WHERE item_id = ? ORDER BY plaid_account_id`,
		itemID,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.PlaidAccount{}
	for rows.Next() {
		a, err := scanPlaidAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, mapErr(rows.Err())
}

// CountPlaidItemsByUser returns the number of non-revoked Items owned by a user.
func (s *Store) CountPlaidItemsByUser(ctx context.Context, userID int64) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM plaid_items WHERE user_id = ? AND status != ?`,
		userID, string(domain.PlaidItemRevoked)).Scan(&n)
	if err != nil {
		return 0, mapErr(err)
	}
	return n, nil
}

func (s *Store) ListPlaidItems(ctx context.Context, userID int64) ([]domain.PlaidItemView, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, institution_name, status, last_synced_at, last_checked_at, last_failed_update,
			initial_update_complete, historical_update_complete, last_error
		FROM plaid_items
		WHERE user_id = ? AND status != ?
		ORDER BY id`, userID, string(domain.PlaidItemRevoked))
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.PlaidItemView{}
	for rows.Next() {
		var (
			v                   domain.PlaidItemView
			status              string
			lastSynced          sql.NullString
			lastChecked         sql.NullString
			lastFailed          sql.NullString
			initial, historical int
		)
		if err := rows.Scan(&v.ID, &v.InstitutionName, &status, &lastSynced, &lastChecked, &lastFailed,
			&initial, &historical, &v.LastError); err != nil {
			return nil, mapErr(err)
		}
		v.Status = domain.PlaidItemStatus(status)
		if lastSynced.Valid {
			t, err := parseTime(lastSynced.String)
			if err != nil {
				return nil, err
			}
			v.LastSyncedAt = &t
		}
		if lastChecked.Valid {
			s := lastChecked.String
			v.LastCheckedAt = &s
		}
		if lastFailed.Valid {
			s := lastFailed.String
			v.LastFailedUpdate = &s
		}
		v.InitialUpdateComplete = initial != 0
		v.HistoricalUpdateComplete = historical != 0
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr(err)
	}
	for i := range out {
		accounts, err := s.plaidAccountViews(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Accounts = accounts
		summary, err := s.newestPlaidJobSummary(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Sync = summary
	}
	return out, nil
}

// plaidAccountViews shows the saved name for mapped accounts. The bank name in
// plaid_accounts stays as the original candidate name.
func (s *Store) plaidAccountViews(
	ctx context.Context,
	itemID int64,
) ([]domain.PlaidAccountView, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT pa.plaid_account_id, pa.account_id, COALESCE(a.name, pa.name),
			pa.official_name, pa.mask, pa.type, pa.subtype, pa.currency,
			pa.supported, pa.unsupported_reason, pa.import_from, pa.mapped_at
		FROM plaid_accounts pa
		LEFT JOIN accounts a ON a.id = pa.account_id
		WHERE pa.item_id = ? ORDER BY pa.plaid_account_id`, itemID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []domain.PlaidAccountView{}
	for rows.Next() {
		var (
			v          domain.PlaidAccountView
			accountID  sql.NullInt64
			importFrom sql.NullString
			mappedAt   sql.NullString
			supported  int
		)
		err := rows.Scan(
			&v.PlaidAccountID, &accountID, &v.Name, &v.OfficialName, &v.Mask,
			&v.Type, &v.Subtype, &v.Currency, &supported, &v.UnsupportedReason,
			&importFrom, &mappedAt,
		)
		if err != nil {
			return nil, mapErr(err)
		}
		if accountID.Valid {
			id := accountID.Int64
			v.AccountID = &id
		}
		if importFrom.Valid {
			s := importFrom.String
			v.ImportFrom = &s
		}
		v.Supported = supported != 0
		v.Mapped = accountID.Valid
		out = append(out, v)
	}
	return out, mapErr(rows.Err())
}

func (s *Store) UpdatePlaidItemStatus(
	ctx context.Context,
	id int64,
	status domain.PlaidItemStatus,
	lastError string,
) error {
	now := parseNow().Format(timeLayout)
	res, err := s.DB.ExecContext(ctx,
		`UPDATE plaid_items
		 SET status = ?, last_error = ?,
		     status_changed_at = CASE WHEN status <> ? THEN ? ELSE status_changed_at END,
		     updated_at = ?
		 WHERE id = ?`,
		string(status), lastError, string(status), now, now, id)
	return execOne(res, err)
}

func (s *Store) UpdatePlaidItemFlags(
	ctx context.Context,
	id int64,
	initial, historical bool,
) error {
	now := parseNow().Format(timeLayout)
	res, err := s.DB.ExecContext(
		ctx,
		`UPDATE plaid_items SET initial_update_complete = ?, historical_update_complete = ?, updated_at = ? WHERE id = ?`,
		boolInt(initial),
		boolInt(historical),
		now,
		id,
	)
	return execOne(res, err)
}

func (s *Store) SetPlaidAccountsCheck(ctx context.Context, id int64, at *string) error {
	now := parseNow().Format(timeLayout)
	res, err := s.DB.ExecContext(ctx,
		`UPDATE plaid_items SET last_accounts_check_at = ?, updated_at = ? WHERE id = ?`,
		nullString(at), now, id)
	return execOne(res, err)
}

func (s *Store) SetPlaidItemChecked(
	ctx context.Context,
	id int64,
	lastChecked, lastFailed *string,
) error {
	now := parseNow().Format(timeLayout)
	res, err := s.DB.ExecContext(
		ctx,
		`UPDATE plaid_items SET last_checked_at = ?, last_failed_update = ?, last_item_check_at = ?, updated_at = ? WHERE id = ?`,
		nullString(lastChecked),
		nullString(lastFailed),
		now,
		now,
		id,
	)
	return execOne(res, err)
}

// ClearPlaidItemError clears the last error after a successful sync.
func (s *Store) ClearPlaidItemError(ctx context.Context, id int64) error {
	now := parseNow().Format(timeLayout)
	_, err := s.DB.ExecContext(
		ctx,
		`UPDATE plaid_items SET last_error = '', updated_at = ? WHERE id = ? AND status = ?`,
		now,
		id,
		string(domain.PlaidItemActive),
	)
	return mapErr(err)
}

func (s *Store) SetPlaidItemSynced(
	ctx context.Context,
	id int64,
	cursor string,
	lastSynced time.Time,
) error {
	now := parseNow().Format(timeLayout)
	res, err := s.DB.ExecContext(
		ctx,
		`UPDATE plaid_items SET cursor = ?, last_synced_at = ?, updated_at = ? WHERE id = ?`,
		cursor,
		lastSynced.UTC().Format(timeLayout),
		now,
		id,
	)
	return execOne(res, err)
}

func (s *Store) SetPlaidItemResyncRequested(ctx context.Context, id int64, value bool) error {
	now := parseNow().Format(timeLayout)
	res, err := s.DB.ExecContext(ctx,
		`UPDATE plaid_items SET resync_requested = ?, updated_at = ? WHERE id = ?`,
		boolInt(value), now, id)
	return execOne(res, err)
}

func (s *Store) SetPlaidSyncLoopCursor(ctx context.Context, id int64, cursor *string) error {
	now := parseNow().Format(timeLayout)
	res, err := s.DB.ExecContext(ctx,
		`UPDATE plaid_items SET sync_loop_cursor = ?, updated_at = ? WHERE id = ?`,
		nullString(cursor), now, id)
	return execOne(res, err)
}

func (s *Store) ResetPlaidCursor(ctx context.Context, id int64) error {
	now := parseNow().Format(timeLayout)
	res, err := s.DB.ExecContext(ctx, `
		UPDATE plaid_items
		SET cursor = '', sync_loop_cursor = NULL, resync_requested = 0, updated_at = ?
		WHERE id = ?`, now, id)
	return execOne(res, err)
}

func (s *Store) SetPlaidConsentExpiration(
	ctx context.Context,
	id int64,
	consentExpiration *string,
) error {
	now := parseNow().Format(timeLayout)
	res, err := s.DB.ExecContext(ctx, `
		UPDATE plaid_items
		SET consent_expiration_time = ?, updated_at = ?
		WHERE id = ?`, nullString(consentExpiration), now, id)
	return execOne(res, err)
}

func (s *Store) GetPlaidSyncContext(
	ctx context.Context,
	id int64,
) (domain.PlaidItem, []domain.PlaidAccount, error) {
	item, err := s.GetPlaidItem(ctx, id)
	if err != nil {
		return domain.PlaidItem{}, nil, err
	}
	accounts, err := s.ListPlaidAccounts(ctx, id)
	if err != nil {
		return domain.PlaidItem{}, nil, err
	}
	return item, accounts, nil
}

func (s *Store) DeletePlaidAccounts(ctx context.Context, itemID int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM plaid_accounts WHERE item_id = ?`, itemID)
	return mapErr(err)
}

func (s *Store) DeletePlaidAccountMapping(
	ctx context.Context,
	itemID int64,
	plaidAccountID string,
) error {
	_, err := s.DB.ExecContext(ctx,
		`DELETE FROM plaid_accounts WHERE item_id = ? AND plaid_account_id = ?`,
		itemID, plaidAccountID)
	return mapErr(err)
}

func (s *Store) RevokePlaidItem(ctx context.Context, id int64) error {
	now := parseNow().Format(timeLayout)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return mapErr(err)
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
		UPDATE plaid_items
		SET access_token_enc = NULL, status = ?, last_error = ?, status_changed_at = ?, updated_at = ?
		WHERE id = ?`,
		string(domain.PlaidItemRevoked), "revoked", now, now, id)
	if err := execOneTx(res, err); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE plaid_sync_jobs
		SET state = 'failed', last_error = 'cancelled', finished_at = ?
		WHERE item_id = ? AND state = 'queued'`, now, id)
	if err != nil {
		return mapErr(err)
	}
	return mapErr(tx.Commit())
}

func (s *Store) ResolvePlaidTransaction(
	ctx context.Context,
	transactionID, amountMinor int64,
	fxRate string,
) (domain.Transaction, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return domain.Transaction{}, mapErr(err)
	}
	defer tx.Rollback()

	var (
		source           string
		needsReview      int
		originalCurrency string
		userEditedFields string
	)
	err = tx.QueryRowContext(ctx, `
		SELECT source, needs_review, original_currency, user_edited_fields
		FROM transactions
		WHERE id = ? AND deleted_at IS NULL`, transactionID).
		Scan(&source, &needsReview, &originalCurrency, &userEditedFields)
	if err != nil {
		return domain.Transaction{}, mapErr(err)
	}
	if source != "plaid" || needsReview == 0 || strings.TrimSpace(originalCurrency) == "" {
		return domain.Transaction{}, fmt.Errorf(
			"%w: transaction does not need plaid review",
			domain.ErrConflict,
		)
	}
	edited := addEditedField(userEditedFields, "amount_minor")
	now := parseNow().Format(timeLayout)
	_, err = tx.ExecContext(ctx, `
		UPDATE transactions
		SET amount_minor = ?, currency = 'CAD', fx_rate = ?, needs_review = 0, review_reason = '',
			user_edited_fields = ?, updated_at = ?
		WHERE id = ?`, amountMinor, fxRate, edited, now, transactionID)
	if err != nil {
		return domain.Transaction{}, mapErr(err)
	}
	if err := tx.Commit(); err != nil {
		return domain.Transaction{}, mapErr(err)
	}
	return s.GetTransaction(ctx, transactionID)
}

func execOne(res sql.Result, err error) error {
	if err != nil {
		return mapErr(err)
	}
	n, e := res.RowsAffected()
	if e != nil {
		return e
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func execOneTx(res sql.Result, err error) error {
	if err != nil {
		return mapErr(err)
	}
	n, e := res.RowsAffected()
	if e != nil {
		return e
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func nullTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(timeLayout)
}
