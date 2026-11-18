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
		last_synced_at, last_checked_at, last_accounts_check_at, last_failed_update, last_error,
		created_at, updated_at
	FROM plaid_items`

func scanPlaidItem(row rowScanner) (domain.PlaidItem, error) {
	var (
		it                                           domain.PlaidItem
		status                                       string
		accessToken                                  []byte
		cursor, lastError                            string
		syncLoop, consent, lastChecked, lastAccounts sql.NullString
		lastFailed, lastSynced                       sql.NullString
		createdAt, updatedAt                         string
		resync, initialComplete, historicalComplete  int
	)
	err := row.Scan(
		&it.ID, &it.UserID, &it.PlaidItemID, &it.InstitutionID, &it.InstitutionName,
		&accessToken, &it.AccessTokenKeyVersion, &cursor, &syncLoop, &resync,
		&initialComplete, &historicalComplete, &status, &consent,
		&lastSynced, &lastChecked, &lastAccounts, &lastFailed, &lastError,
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

func (s *Store) CreatePlaidItem(ctx context.Context, item domain.PlaidItem, accounts []domain.PlaidAccount) (domain.PlaidItem, error) {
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
	res, err := tx.ExecContext(ctx, `
		INSERT INTO plaid_items (
			user_id, plaid_item_id, institution_id, institution_name,
			access_token_enc, access_token_key_version, cursor, sync_loop_cursor, resync_requested,
			initial_update_complete, historical_update_complete, status, consent_expiration_time,
			last_synced_at, last_checked_at, last_accounts_check_at, last_failed_update, last_error,
			created_at, updated_at
		 ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.UserID, item.PlaidItemID, item.InstitutionID, item.InstitutionName,
		item.AccessTokenEnc, item.AccessTokenKeyVersion, item.Cursor, nullString(item.SyncLoopCursor), boolInt(item.ResyncRequested),
		boolInt(item.InitialUpdateComplete), boolInt(item.HistoricalUpdateComplete), string(item.Status), nullString(item.ConsentExpirationTime),
		nullTime(item.LastSyncedAt), nullString(item.LastCheckedAt), nullString(item.LastAccountsCheckAt), nullString(item.LastFailedUpdate), item.LastError,
		now, now,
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

func (s *Store) GetPlaidItemByPlaidID(ctx context.Context, plaidItemID string) (domain.PlaidItem, error) {
	return scanPlaidItem(s.DB.QueryRowContext(ctx, plaidItemSelect+` WHERE plaid_item_id = ?`, plaidItemID))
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

func (s *Store) ListPlaidAccounts(ctx context.Context, itemID int64) ([]domain.PlaidAccount, error) {
	rows, err := s.DB.QueryContext(ctx, plaidAccountSelect+` WHERE item_id = ? ORDER BY plaid_account_id`, itemID)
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

func (s *Store) plaidAccountViews(ctx context.Context, itemID int64) ([]domain.PlaidAccountView, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT plaid_account_id, account_id, name, official_name, mask,
			type, subtype, currency, supported, unsupported_reason, import_from, mapped_at
		FROM plaid_accounts WHERE item_id = ? ORDER BY plaid_account_id`, itemID)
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
		if err := rows.Scan(&v.PlaidAccountID, &accountID, &v.Name, &v.OfficialName, &v.Mask,
			&v.Type, &v.Subtype, &v.Currency, &supported, &v.UnsupportedReason, &importFrom, &mappedAt); err != nil {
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

func scanPlaidJob(row rowScanner) (domain.PlaidSyncJob, error) {
	var (
		j                     domain.PlaidSyncJob
		state                 string
		runAfter, createdAt   string
		startedAt, finishedAt sql.NullString
	)
	err := row.Scan(
		&j.ID, &j.ItemID, &state, &j.Attempts, &runAfter, &startedAt, &finishedAt,
		&j.AddedCount, &j.ModifiedCount, &j.RemovedCount, &j.SkippedCount, &j.LastError, &createdAt,
	)
	if err != nil {
		return domain.PlaidSyncJob{}, mapErr(err)
	}
	j.State = domain.PlaidJobState(state)
	var e error
	j.RunAfter, e = parseTime(runAfter)
	if e != nil {
		return domain.PlaidSyncJob{}, e
	}
	j.CreatedAt, e = parseTime(createdAt)
	if e != nil {
		return domain.PlaidSyncJob{}, e
	}
	if startedAt.Valid {
		t, err := parseTime(startedAt.String)
		if err != nil {
			return domain.PlaidSyncJob{}, err
		}
		j.StartedAt = &t
	}
	if finishedAt.Valid {
		t, err := parseTime(finishedAt.String)
		if err != nil {
			return domain.PlaidSyncJob{}, err
		}
		j.FinishedAt = &t
	}
	return j, nil
}

const plaidJobSelect = `
	SELECT id, item_id, state, attempts, run_after, started_at, finished_at,
		added_count, modified_count, removed_count, skipped_count, last_error, created_at
	FROM plaid_sync_jobs`

func (s *Store) newestPlaidJobSummary(ctx context.Context, itemID int64) (*domain.PlaidJobSummary, error) {
	row := s.DB.QueryRowContext(ctx, plaidJobSelect+` WHERE item_id = ? ORDER BY id DESC LIMIT 1`, itemID)
	j, err := scanPlaidJob(row)
	if err != nil {
		if err == domain.ErrNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &domain.PlaidJobSummary{
		ID:            j.ID,
		State:         j.State,
		AddedCount:    j.AddedCount,
		ModifiedCount: j.ModifiedCount,
		RemovedCount:  j.RemovedCount,
		SkippedCount:  j.SkippedCount,
		LastError:     j.LastError,
		FinishedAt:    j.FinishedAt,
	}, nil
}

func (s *Store) UpdatePlaidItemStatus(ctx context.Context, id int64, status domain.PlaidItemStatus, lastError string) error {
	now := parseNow().Format(timeLayout)
	res, err := s.DB.ExecContext(ctx,
		`UPDATE plaid_items SET status = ?, last_error = ?, updated_at = ? WHERE id = ?`,
		string(status), lastError, now, id)
	return execOne(res, err)
}

func (s *Store) UpdatePlaidItemFlags(ctx context.Context, id int64, initial, historical bool) error {
	now := parseNow().Format(timeLayout)
	res, err := s.DB.ExecContext(ctx,
		`UPDATE plaid_items SET initial_update_complete = ?, historical_update_complete = ?, updated_at = ? WHERE id = ?`,
		boolInt(initial), boolInt(historical), now, id)
	return execOne(res, err)
}

func (s *Store) SetPlaidAccountsCheck(ctx context.Context, id int64, at *string) error {
	now := parseNow().Format(timeLayout)
	res, err := s.DB.ExecContext(ctx,
		`UPDATE plaid_items SET last_accounts_check_at = ?, updated_at = ? WHERE id = ?`,
		nullString(at), now, id)
	return execOne(res, err)
}

func (s *Store) SetPlaidItemChecked(ctx context.Context, id int64, lastChecked, lastFailed *string) error {
	now := parseNow().Format(timeLayout)
	res, err := s.DB.ExecContext(ctx,
		`UPDATE plaid_items SET last_checked_at = ?, last_failed_update = ?, updated_at = ? WHERE id = ?`,
		nullString(lastChecked), nullString(lastFailed), now, id)
	return execOne(res, err)
}

func (s *Store) SetPlaidItemSynced(ctx context.Context, id int64, cursor string, lastSynced time.Time) error {
	now := parseNow().Format(timeLayout)
	res, err := s.DB.ExecContext(ctx,
		`UPDATE plaid_items SET cursor = ?, last_synced_at = ?, updated_at = ? WHERE id = ?`,
		cursor, lastSynced.UTC().Format(timeLayout), now, id)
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

func (s *Store) SetPlaidConsentExpiration(ctx context.Context, id int64, consentExpiration *string) error {
	now := parseNow().Format(timeLayout)
	res, err := s.DB.ExecContext(ctx, `
		UPDATE plaid_items
		SET consent_expiration_time = ?, updated_at = ?
		WHERE id = ?`, nullString(consentExpiration), now, id)
	return execOne(res, err)
}

func (s *Store) GetPlaidSyncContext(ctx context.Context, id int64) (domain.PlaidItem, []domain.PlaidAccount, error) {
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

func (s *Store) DeletePlaidAccountMapping(ctx context.Context, itemID int64, plaidAccountID string) error {
	_, err := s.DB.ExecContext(ctx,
		`DELETE FROM plaid_accounts WHERE item_id = ? AND plaid_account_id = ?`,
		itemID, plaidAccountID)
	return mapErr(err)
}

func (s *Store) LatestPlaidJobStart(ctx context.Context, itemID int64) (*time.Time, error) {
	var started sql.NullString
	err := s.DB.QueryRowContext(ctx, `
		SELECT started_at FROM plaid_sync_jobs
		WHERE item_id = ? AND started_at IS NOT NULL
		ORDER BY id DESC LIMIT 1`, itemID).Scan(&started)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, mapErr(err)
	}
	if !started.Valid {
		return nil, nil
	}
	t, err := parseTime(started.String)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Store) ResolvePlaidTransaction(ctx context.Context, transactionID, amountMinor int64, fxRate string) (domain.Transaction, error) {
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
		return domain.Transaction{}, fmt.Errorf("%w: transaction does not need plaid review", domain.ErrConflict)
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

func (s *Store) RevokePlaidItem(ctx context.Context, id int64) error {
	now := parseNow().Format(timeLayout)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return mapErr(err)
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
		UPDATE plaid_items
		SET access_token_enc = NULL, status = ?, last_error = ?, updated_at = ?
		WHERE id = ?`,
		string(domain.PlaidItemRevoked), "revoked", now, id)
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

func (s *Store) UpsertPlaidCandidates(ctx context.Context, itemID int64, accounts []domain.PlaidAccount) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return mapErr(err)
	}
	defer tx.Rollback()
	now := parseNow().Format(timeLayout)
	for _, a := range accounts {
		var existingAccountID sql.NullInt64
		var existingImportFrom, existingMappedAt sql.NullString
		err := tx.QueryRowContext(ctx, `
			SELECT account_id, import_from, mapped_at FROM plaid_accounts WHERE plaid_account_id = ?`,
			a.PlaidAccountID).Scan(&existingAccountID, &existingImportFrom, &existingMappedAt)
		if err == sql.ErrNoRows {
			_, err = tx.ExecContext(ctx, `
				INSERT INTO plaid_accounts (
					plaid_account_id, item_id, account_id, name, official_name, mask,
					type, subtype, currency, supported, unsupported_reason,
					import_from, mapped_at, created_at, updated_at
				) VALUES (?, ?, NULL, ?, ?, ?, ?, ?, ?, ?, ?, NULL, NULL, ?, ?)`,
				a.PlaidAccountID, itemID, a.Name, a.OfficialName, a.Mask,
				a.Type, a.Subtype, a.Currency, boolInt(a.Supported), a.UnsupportedReason,
				now, now,
			)
			if err != nil {
				return mapErr(err)
			}
			continue
		}
		if err != nil {
			return mapErr(err)
		}
		// Update metadata of existing candidate. Never clear mapping.
		_, err = tx.ExecContext(ctx, `
			UPDATE plaid_accounts
			SET item_id = ?, name = ?, official_name = ?, mask = ?, type = ?, subtype = ?,
				currency = ?, supported = ?, unsupported_reason = ?, updated_at = ?
			WHERE plaid_account_id = ?`,
			itemID, a.Name, a.OfficialName, a.Mask, a.Type, a.Subtype,
			a.Currency, boolInt(a.Supported), a.UnsupportedReason, now, a.PlaidAccountID,
		)
		if err != nil {
			return mapErr(err)
		}
		_ = existingAccountID
		_ = existingImportFrom
		_ = existingMappedAt
	}
	return mapErr(tx.Commit())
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

func (s *Store) CreatePlaidMappings(ctx context.Context, itemID int64, mappings []domain.PlaidMapping) ([]domain.Account, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, mapErr(err)
	}
	defer tx.Rollback()

	var userID int64
	err = tx.QueryRowContext(ctx, `SELECT user_id FROM plaid_items WHERE id = ?`, itemID).Scan(&userID)
	if err != nil {
		return nil, mapErr(err)
	}

	now := parseNow()
	nowStr := now.UTC().Format(timeLayout)
	created := []domain.Account{}
	for _, m := range mappings {
		var (
			pa                   domain.PlaidAccount
			accountID            sql.NullInt64
			importFrom           sql.NullString
			mappedAt             sql.NullString
			supported            int
			createdAt, updatedAt string
		)
		err := tx.QueryRowContext(ctx, plaidAccountSelect+` WHERE plaid_account_id = ? AND item_id = ?`, m.PlaidAccountID, itemID).
			Scan(&pa.PlaidAccountID, &pa.ItemID, &accountID, &pa.Name, &pa.OfficialName, &pa.Mask,
				&pa.Type, &pa.Subtype, &pa.Currency, &supported, &pa.UnsupportedReason,
				&importFrom, &mappedAt, &createdAt, &updatedAt)
		if err != nil {
			return nil, mapErr(err)
		}
		pa.Supported = supported != 0
		if accountID.Valid {
			return nil, fmt.Errorf("%w: plaid account already mapped", domain.ErrConflict)
		}
		if !pa.Supported || strings.EqualFold(pa.Type, "investment") {
			reason := pa.UnsupportedReason
			if reason == "" {
				reason = "account type is not supported"
			}
			return nil, domain.Invalid("account", reason)
		}
		if !strings.EqualFold(strings.TrimSpace(pa.Currency), "CAD") {
			return nil, domain.Invalid("currency", "currency must be CAD")
		}
		acctType, err := mapPlaidAccountType(pa.Type, pa.Subtype)
		if err != nil {
			return nil, err
		}
		name := strings.TrimSpace(m.Name)
		if name == "" {
			name = strings.TrimSpace(pa.Name)
			if pa.Mask != "" {
				if name == "" {
					name = "Account (" + pa.Mask + ")"
				} else {
					name = name + " (" + pa.Mask + ")"
				}
			}
		}
		if name == "" {
			return nil, domain.Invalid("name", "name is required")
		}
		if len(name) > domain.MaxAccountName {
			return nil, domain.Invalid("name", fmt.Sprintf("name must be at most %d characters", domain.MaxAccountName))
		}
		importFromVal := strings.TrimSpace(m.ImportFrom)
		if importFromVal != "" {
			if err := domain.ValidateDate(importFromVal, "import_from"); err != nil {
				return nil, err
			}
		} else {
			return nil, domain.Invalid("import_from", "import_from is required")
		}

		res, err := tx.ExecContext(ctx, `
			INSERT INTO accounts (user_id, name, type, currency, format, created_at)
			VALUES (?, ?, ?, 'CAD', '', ?)`,
			userID, name, string(acctType), nowStr)
		if err != nil {
			return nil, mapErr(err)
		}
		acctID, err := res.LastInsertId()
		if err != nil {
			return nil, err
		}
		_, err = tx.ExecContext(ctx, `
			UPDATE plaid_accounts
			SET account_id = ?, import_from = ?, mapped_at = ?, updated_at = ?
			WHERE plaid_account_id = ? AND item_id = ?`,
			acctID, importFromVal, nowStr, nowStr, m.PlaidAccountID, itemID)
		if err != nil {
			return nil, mapErr(err)
		}
		created = append(created, domain.Account{
			ID:          acctID,
			UserID:      userID,
			Name:        name,
			Type:        acctType,
			Currency:    "CAD",
			Format:      "",
			PlaidLinked: true,
			CreatedAt:   now,
		})
	}

	_, err = tx.ExecContext(ctx, `UPDATE plaid_items SET resync_requested = 1, updated_at = ? WHERE id = ?`, nowStr, itemID)
	if err != nil {
		return nil, mapErr(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, mapErr(err)
	}
	return created, nil
}

func mapPlaidAccountType(typ, subtype string) (domain.AccountType, error) {
	t := strings.ToLower(strings.TrimSpace(typ))
	st := strings.ToLower(strings.TrimSpace(subtype))
	switch {
	case t == "depository" && st == "checking":
		return domain.AccountChequing, nil
	case t == "depository" && st == "savings":
		return domain.AccountSavings, nil
	case t == "credit" && st == "credit card":
		return domain.AccountCreditCard, nil
	case t == "investment":
		return "", domain.Invalid("type", "investment accounts are not supported")
	default:
		return "", domain.Invalid("type", "account type is not supported")
	}
}

func (s *Store) QueuePlaidJob(ctx context.Context, itemID int64, runAfter time.Time, expedite bool) (domain.PlaidSyncJob, error) {
	now := parseNow()
	nowStr := now.UTC().Format(timeLayout)
	runAfterStr := runAfter.UTC().Format(timeLayout)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return domain.PlaidSyncJob{}, mapErr(err)
	}
	defer tx.Rollback()

	// If running job exists, ensure one queued follow-up exists.
	var runningID int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM plaid_sync_jobs WHERE item_id = ? AND state = 'running'`, itemID).Scan(&runningID)
	if err == nil {
		var queuedID int64
		err = tx.QueryRowContext(ctx, `SELECT id FROM plaid_sync_jobs WHERE item_id = ? AND state = 'queued'`, itemID).Scan(&queuedID)
		if err == sql.ErrNoRows {
			res, err := tx.ExecContext(ctx, `
				INSERT INTO plaid_sync_jobs (item_id, state, attempts, run_after, created_at)
				VALUES (?, 'queued', 0, ?, ?)`, itemID, runAfterStr, nowStr)
			if err != nil {
				return domain.PlaidSyncJob{}, mapErr(err)
			}
			id, _ := res.LastInsertId()
			if err := tx.Commit(); err != nil {
				return domain.PlaidSyncJob{}, mapErr(err)
			}
			return s.getPlaidJob(ctx, id)
		}
		if err != nil {
			return domain.PlaidSyncJob{}, mapErr(err)
		}
		if expedite {
			_, err = tx.ExecContext(ctx, `
				UPDATE plaid_sync_jobs SET run_after = ? WHERE id = ? AND run_after > ?`,
				runAfterStr, queuedID, runAfterStr)
			if err != nil {
				return domain.PlaidSyncJob{}, mapErr(err)
			}
		}
		if err := tx.Commit(); err != nil {
			return domain.PlaidSyncJob{}, mapErr(err)
		}
		return s.getPlaidJob(ctx, queuedID)
	}
	if err != sql.ErrNoRows {
		return domain.PlaidSyncJob{}, mapErr(err)
	}

	// If queued job exists, return it and optionally expedite.
	var queuedID int64
	var queuedRunAfter string
	err = tx.QueryRowContext(ctx, `SELECT id, run_after FROM plaid_sync_jobs WHERE item_id = ? AND state = 'queued'`, itemID).
		Scan(&queuedID, &queuedRunAfter)
	if err == nil {
		if expedite {
			_, err = tx.ExecContext(ctx, `
				UPDATE plaid_sync_jobs SET run_after = ? WHERE id = ? AND run_after > ?`,
				runAfterStr, queuedID, runAfterStr)
			if err != nil {
				return domain.PlaidSyncJob{}, mapErr(err)
			}
		}
		if err := tx.Commit(); err != nil {
			return domain.PlaidSyncJob{}, mapErr(err)
		}
		return s.getPlaidJob(ctx, queuedID)
	}
	if err != sql.ErrNoRows {
		return domain.PlaidSyncJob{}, mapErr(err)
	}

	res, err := tx.ExecContext(ctx, `
		INSERT INTO plaid_sync_jobs (item_id, state, attempts, run_after, created_at)
		VALUES (?, 'queued', 0, ?, ?)`, itemID, runAfterStr, nowStr)
	if err != nil {
		// Handle race with partial unique index.
		if isConflictErr(err) {
			_ = tx.Rollback()
			return s.findOrQueuePlaidJob(ctx, itemID, runAfter, expedite)
		}
		return domain.PlaidSyncJob{}, mapErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.PlaidSyncJob{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.PlaidSyncJob{}, mapErr(err)
	}
	return s.getPlaidJob(ctx, id)
}

func (s *Store) findOrQueuePlaidJob(ctx context.Context, itemID int64, runAfter time.Time, expedite bool) (domain.PlaidSyncJob, error) {
	// Retry read after conflict.
	row := s.DB.QueryRowContext(ctx, plaidJobSelect+` WHERE item_id = ? AND state IN ('queued','running') ORDER BY id DESC LIMIT 1`, itemID)
	j, err := scanPlaidJob(row)
	if err == nil {
		if expedite && j.State == domain.PlaidJobQueued && j.RunAfter.After(runAfter) {
			_, _ = s.DB.ExecContext(ctx, `UPDATE plaid_sync_jobs SET run_after = ? WHERE id = ?`, runAfter.UTC().Format(timeLayout), j.ID)
			return s.getPlaidJob(ctx, j.ID)
		}
		if j.State == domain.PlaidJobRunning {
			// Ensure queued follow-up.
			return s.QueuePlaidJob(ctx, itemID, runAfter, expedite)
		}
		return j, nil
	}
	return domain.PlaidSyncJob{}, err
}

func (s *Store) getPlaidJob(ctx context.Context, id int64) (domain.PlaidSyncJob, error) {
	return scanPlaidJob(s.DB.QueryRowContext(ctx, plaidJobSelect+` WHERE id = ?`, id))
}

// GetPlaidJob returns one sync job by id.
func (s *Store) GetPlaidJob(ctx context.Context, id int64) (domain.PlaidSyncJob, error) {
	return s.getPlaidJob(ctx, id)
}

func (s *Store) ClaimPlaidJob(ctx context.Context) (domain.PlaidSyncJob, error) {
	now := parseNow()
	nowStr := now.UTC().Format(timeLayout)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return domain.PlaidSyncJob{}, mapErr(err)
	}
	defer tx.Rollback()
	var id int64
	err = tx.QueryRowContext(ctx, `
		SELECT id FROM plaid_sync_jobs
		WHERE state = 'queued' AND run_after <= ?
		ORDER BY run_after, id
		LIMIT 1`, nowStr).Scan(&id)
	if err != nil {
		if err == sql.ErrNoRows {
			return domain.PlaidSyncJob{}, domain.ErrNotFound
		}
		return domain.PlaidSyncJob{}, mapErr(err)
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE plaid_sync_jobs
		SET state = 'running', started_at = ?, attempts = attempts + 1
		WHERE id = ? AND state = 'queued'`, nowStr, id)
	if err != nil {
		return domain.PlaidSyncJob{}, mapErr(err)
	}
	if err := tx.Commit(); err != nil {
		return domain.PlaidSyncJob{}, mapErr(err)
	}
	return s.getPlaidJob(ctx, id)
}

func (s *Store) FinishPlaidJob(ctx context.Context, jobID int64, added, modified, removed, skipped int, lastError string) error {
	now := parseNow().Format(timeLayout)
	res, err := s.DB.ExecContext(ctx, `
		UPDATE plaid_sync_jobs
		SET state = 'done', added_count = ?, modified_count = ?, removed_count = ?, skipped_count = ?,
			last_error = ?, finished_at = ?
		WHERE id = ?`, added, modified, removed, skipped, lastError, now, jobID)
	return execOne(res, err)
}

func (s *Store) FailPlaidJob(ctx context.Context, jobID int64, lastError string, retryAfter time.Time) error {
	now := parseNow().Format(timeLayout)
	res, err := s.DB.ExecContext(ctx, `
		UPDATE plaid_sync_jobs
		SET state = 'failed', last_error = ?, finished_at = ?
		WHERE id = ?`, lastError, now, jobID)
	_ = retryAfter
	return execOne(res, err)
}

// WaitPlaidJobStop waits until no running job exists for one Item.
// It returns nil when the timeout expires; the caller decides the next step.
func (s *Store) WaitPlaidJobStop(ctx context.Context, itemID int64, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		var running int
		err := s.DB.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM plaid_sync_jobs WHERE item_id = ? AND state = 'running'`,
			itemID).Scan(&running)
		if err != nil {
			return mapErr(err)
		}
		if running == 0 || time.Now().After(deadline) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (s *Store) MarkRunningPlaidJobsFailed(ctx context.Context) error {
	now := parseNow().Format(timeLayout)
	_, err := s.DB.ExecContext(ctx, `
		UPDATE plaid_sync_jobs
		SET state = 'failed', last_error = 'server restarted', finished_at = ?
		WHERE state = 'running'`, now)
	return mapErr(err)
}

func (s *Store) QueueStalePlaidItems(ctx context.Context) (int, error) {
	// Queue a job for each active Item with a token and no queued/running job
	// when last_synced_at is NULL or older than 24 hours.
	cutoff := parseNow().Add(-24 * time.Hour).UTC().Format(timeLayout)
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id FROM plaid_items
		WHERE status = ? AND access_token_enc IS NOT NULL
			AND (last_synced_at IS NULL OR last_synced_at < ?)
			AND NOT EXISTS (
				SELECT 1 FROM plaid_sync_jobs j
				WHERE j.item_id = plaid_items.id AND j.state IN ('queued', 'running')
			)`, string(domain.PlaidItemActive), cutoff)
	if err != nil {
		return 0, mapErr(err)
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return 0, mapErr(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return 0, mapErr(err)
	}
	count := 0
	runAfter := parseNow()
	for _, id := range ids {
		if _, err := s.QueuePlaidJob(ctx, id, runAfter, false); err == nil {
			count++
		} else {
			return count, err
		}
	}
	return count, nil
}

func isConflictErr(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func (s *Store) ApplyPlaidPage(ctx context.Context, itemID int64, added []domain.PlaidTransaction, modified []domain.PlaidTransaction, removed []domain.PlaidRemoved, nextCursor string, hasMore bool) (addedN, modifiedN, removedN, skippedN int, err error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, 0, 0, mapErr(err)
	}
	defer tx.Rollback()

	var status string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM plaid_items WHERE id = ?`, itemID).Scan(&status); err != nil {
		return 0, 0, 0, 0, mapErr(err)
	}
	if status != string(domain.PlaidItemActive) {
		return 0, 0, 0, 0, domain.ErrPlaidInactive
	}

	// Map plaid_account_id -> local account and import_from for mapped accounts.
	type mapInfo struct {
		AccountID  int64
		ImportFrom string
	}
	mapped := map[string]mapInfo{}
	rows, err := tx.QueryContext(ctx, `
		SELECT plaid_account_id, account_id, import_from
		FROM plaid_accounts
		WHERE item_id = ? AND account_id IS NOT NULL`, itemID)
	if err != nil {
		return 0, 0, 0, 0, mapErr(err)
	}
	for rows.Next() {
		var (
			pid        string
			accountID  int64
			importFrom sql.NullString
		)
		if err := rows.Scan(&pid, &accountID, &importFrom); err != nil {
			rows.Close()
			return 0, 0, 0, 0, mapErr(err)
		}
		info := mapInfo{AccountID: accountID}
		if importFrom.Valid {
			info.ImportFrom = importFrom.String
		}
		mapped[pid] = info
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, 0, 0, 0, mapErr(err)
	}
	rows.Close()

	now := parseNow()
	nowStr := now.UTC().Format(timeLayout)

	for _, pt := range added {
		info, ok := mapped[pt.PlaidAccountID]
		if !ok {
			continue
		}
		if info.ImportFrom != "" && pt.Date < info.ImportFrom {
			skippedN++
			continue
		}
		n, s, e := applyAddedPlaidTx(ctx, tx, info.AccountID, pt, nowStr)
		if e != nil {
			return 0, 0, 0, 0, e
		}
		addedN += n
		skippedN += s
	}

	for _, pt := range modified {
		info, ok := mapped[pt.PlaidAccountID]
		if !ok {
			continue
		}
		n, e := applyModifiedPlaidTx(ctx, tx, info.AccountID, pt, nowStr)
		if e != nil {
			return 0, 0, 0, 0, e
		}
		modifiedN += n
	}

	for _, rm := range removed {
		info, ok := mapped[rm.PlaidAccountID]
		if !ok {
			continue
		}
		n, e := applyRemovedPlaidTx(ctx, tx, info.AccountID, rm.PlaidTransactionID, nowStr)
		if e != nil {
			return 0, 0, 0, 0, e
		}
		removedN += n
	}

	// Update cursor and sync state. The status check prevents a late page commit
	// after an unlink or reconnect changes the Item state.
	var res sql.Result
	if hasMore {
		res, err = tx.ExecContext(ctx, `
			UPDATE plaid_items SET cursor = ?, last_synced_at = ?, updated_at = ?
			WHERE id = ? AND status = ?`,
			nextCursor, nowStr, nowStr, itemID, string(domain.PlaidItemActive))
	} else {
		res, err = tx.ExecContext(ctx, `
			UPDATE plaid_items SET cursor = ?, last_synced_at = ?, sync_loop_cursor = NULL, updated_at = ?
			WHERE id = ? AND status = ?`,
			nextCursor, nowStr, nowStr, itemID, string(domain.PlaidItemActive))
	}
	if err != nil {
		return 0, 0, 0, 0, mapErr(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, 0, 0, 0, err
	}
	if n == 0 {
		return 0, 0, 0, 0, domain.ErrPlaidInactive
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, 0, 0, mapErr(err)
	}
	return addedN, modifiedN, removedN, skippedN, nil
}

type plaidRowState struct {
	ID               int64
	DeletedAt        sql.NullString
	DeletedBy        string
	UserEditedFields string
	Pending          int
	NeedsReview      int
	OriginalAmount   sql.NullInt64
	OriginalCurrency string
	AmountMinor      int64
	FxRate           string
	LabelID          sql.NullInt64
	Excluded         int
}

func getPlaidRowByPlaidID(ctx context.Context, tx *sql.Tx, accountID int64, plaidTxID string) (plaidRowState, bool, error) {
	var r plaidRowState
	err := tx.QueryRowContext(ctx, `
		SELECT id, deleted_at, deleted_by, user_edited_fields, pending, needs_review,
			original_amount_minor, original_currency, amount_minor, fx_rate, label_id, excluded
		FROM transactions
		WHERE account_id = ? AND plaid_transaction_id = ?`, accountID, plaidTxID).
		Scan(&r.ID, &r.DeletedAt, &r.DeletedBy, &r.UserEditedFields, &r.Pending, &r.NeedsReview,
			&r.OriginalAmount, &r.OriginalCurrency, &r.AmountMinor, &r.FxRate, &r.LabelID, &r.Excluded)
	if err == sql.ErrNoRows {
		return plaidRowState{}, false, nil
	}
	if err != nil {
		return plaidRowState{}, false, mapErr(err)
	}
	return r, true, nil
}

func plaidCurrencyFields(pt domain.PlaidTransaction) (amountMinor int64, currency string, origAmount sql.NullInt64, origCurrency string, needsReview int, reviewReason string) {
	if !strings.EqualFold(pt.Currency, "CAD") && strings.TrimSpace(pt.Currency) != "" {
		return 0, "CAD", sql.NullInt64{Int64: pt.AmountMinor, Valid: true}, strings.ToUpper(strings.TrimSpace(pt.Currency)), 1, "foreign currency transaction needs CAD amount"
	}
	return pt.AmountMinor, "CAD", sql.NullInt64{}, "", 0, ""
}

func applyAddedPlaidTx(ctx context.Context, tx *sql.Tx, accountID int64, pt domain.PlaidTransaction, now string) (added, skipped int, err error) {
	amt, cur, origAmt, origCur, needsReview, reviewReason := plaidCurrencyFields(pt)

	if pt.PendingTransactionID != nil && *pt.PendingTransactionID != "" {
		existing, found, e := getPlaidRowByPlaidID(ctx, tx, accountID, *pt.PendingTransactionID)
		if e != nil {
			return 0, 0, e
		}
		if found {
			if existing.DeletedBy == "user" {
				// Insert a new posted row.
				return insertPlaidRow(ctx, tx, accountID, pt, amt, cur, origAmt, origCur, needsReview, reviewReason, false, now)
			}
			// Update in place.
			newAmt, newOrigAmt, newOrigCur, newNeedsReview, newReviewReason, newFx := amt, origAmt, origCur, needsReview, reviewReason, ""
			if hasEditedField(existing.UserEditedFields, "amount_minor") {
				newAmt = existing.AmountMinor
				newFx = existing.FxRate
				newNeedsReview = 0
				newReviewReason = ""
				// Keep original fields and currency as CAD context of resolved row.
				if existing.OriginalAmount.Valid {
					newOrigAmt = existing.OriginalAmount
				}
				if existing.OriginalCurrency != "" {
					newOrigCur = existing.OriginalCurrency
				}
			}
			postedOn := pt.Date
			if hasEditedField(existing.UserEditedFields, "posted_on") {
				// keep existing - read it? easier to update conditionally via CASE in SQL is hard; fetch current value
				postedOn = "" // marker
			}
			transactedOn := pt.AuthorizedDate
			clearTransacted := false
			if hasEditedField(existing.UserEditedFields, "transacted_on") {
				transactedOn = nil
				clearTransacted = false // keep the existing value
			}
			// Build update
			sets := []string{"plaid_transaction_id = ?", "pending = 0", "currency = ?", "updated_at = ?"}
			args := []any{pt.PlaidTransactionID, "CAD", now}
			if postedOn != "" {
				sets = append(sets, "posted_on = ?")
				args = append(args, postedOn)
			}
			if !hasEditedField(existing.UserEditedFields, "transacted_on") {
				if transactedOn != nil && *transactedOn != "" {
					sets = append(sets, "transacted_on = ?")
					args = append(args, *transactedOn)
				} else {
					sets = append(sets, "transacted_on = NULL")
				}
			}
			if !hasEditedField(existing.UserEditedFields, "amount_minor") {
				sets = append(sets, "amount_minor = ?", "original_amount_minor = ?", "original_currency = ?", "needs_review = ?", "review_reason = ?", "fx_rate = ?")
				args = append(args, newAmt, nullInt64(newOrigAmt), newOrigCur, newNeedsReview, newReviewReason, newFx)
			} else {
				// keep amount_minor, fx_rate, needs_review=0
				sets = append(sets, "needs_review = 0", "review_reason = ''")
			}
			if !hasEditedField(existing.UserEditedFields, "payee") {
				sets = append(sets, "payee = ?")
				args = append(args, pt.Payee)
			}
			if !hasEditedField(existing.UserEditedFields, "memo") {
				sets = append(sets, "memo = ?")
				args = append(args, pt.Memo)
			}
			if existing.DeletedBy == "bank" {
				sets = append(sets, "deleted_at = NULL", "deleted_by = ''")
			}
			args = append(args, existing.ID)
			_, err = tx.ExecContext(ctx, `UPDATE transactions SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...)
			if err != nil {
				return 0, 0, mapErr(err)
			}
			_ = clearTransacted
			return 1, 0, nil
		}
		// No pending row found; fall through to normal insert/update by plaid_transaction_id.
	}

	existing, found, e := getPlaidRowByPlaidID(ctx, tx, accountID, pt.PlaidTransactionID)
	if e != nil {
		return 0, 0, e
	}
	if found {
		if existing.DeletedBy == "user" {
			return 0, 0, nil
		}
		if existing.DeletedBy == "bank" {
			// Revive and update.
			return reviveAndUpdatePlaidRow(ctx, tx, existing, accountID, pt, amt, cur, origAmt, origCur, needsReview, reviewReason, now)
		}
		// Active: update core fields.
		n, e := updatePlaidCoreFields(ctx, tx, existing, pt, amt, cur, origAmt, origCur, needsReview, reviewReason, now, false)
		return n, 0, e
	}
	return insertPlaidRow(ctx, tx, accountID, pt, amt, cur, origAmt, origCur, needsReview, reviewReason, pt.Pending, now)
}

func insertPlaidRow(ctx context.Context, tx *sql.Tx, accountID int64, pt domain.PlaidTransaction, amt int64, cur string, origAmt sql.NullInt64, origCur string, needsReview int, reviewReason string, pending bool, now string) (added, skipped int, err error) {
	pendingInt := 0
	if pending {
		pendingInt = 1
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO transactions (
			account_id, external_id, posted_on, transacted_on, amount_minor, currency,
			payee, memo, label_id, excluded, deleted_at, deleted_by,
			source_import_id, plaid_transaction_id, source, pending,
			original_amount_minor, original_currency, fx_rate, user_edited_fields,
			needs_review, review_reason, created_at, updated_at
		) VALUES (?, NULL, ?, ?, ?, ?, ?, ?, NULL, 0, NULL, '', NULL, ?, 'plaid', ?, ?, ?, '', '', ?, ?, ?, ?)`,
		accountID, pt.Date, nullString(pt.AuthorizedDate), amt, cur,
		pt.Payee, pt.Memo, pt.PlaidTransactionID, pendingInt,
		nullInt64(origAmt), origCur, needsReview, reviewReason, now, now,
	)
	if err != nil {
		// Unique conflict on retry -> treat as modified if exists.
		if isConflictErr(err) {
			ex, found, e := getPlaidRowByPlaidID(ctx, tx, accountID, pt.PlaidTransactionID)
			if e != nil {
				return 0, 0, e
			}
			if found {
				if ex.DeletedBy == "user" {
					return 0, 0, nil
				}
				if ex.DeletedBy == "bank" {
					return reviveAndUpdatePlaidRow(ctx, tx, ex, accountID, pt, amt, cur, origAmt, origCur, needsReview, reviewReason, now)
				}
				n, e := updatePlaidCoreFields(ctx, tx, ex, pt, amt, cur, origAmt, origCur, needsReview, reviewReason, now, false)
				return n, 0, e
			}
		}
		return 0, 0, mapErr(err)
	}
	return 1, 0, nil
}

func reviveAndUpdatePlaidRow(ctx context.Context, tx *sql.Tx, existing plaidRowState, accountID int64, pt domain.PlaidTransaction, amt int64, cur string, origAmt sql.NullInt64, origCur string, needsReview int, reviewReason string, now string) (added, skipped int, err error) {
	// Revive bank tombstone and update core fields.
	n, e := updatePlaidCoreFields(ctx, tx, existing, pt, amt, cur, origAmt, origCur, needsReview, reviewReason, now, true)
	return n, 0, e
}

func updatePlaidCoreFields(ctx context.Context, tx *sql.Tx, existing plaidRowState, pt domain.PlaidTransaction, amt int64, cur string, origAmt sql.NullInt64, origCur string, needsReview int, reviewReason string, now string, revive bool) (int, error) {
	sets := []string{"updated_at = ?"}
	args := []any{now}

	if !hasEditedField(existing.UserEditedFields, "posted_on") {
		sets = append(sets, "posted_on = ?")
		args = append(args, pt.Date)
	}
	if !hasEditedField(existing.UserEditedFields, "transacted_on") {
		if pt.AuthorizedDate != nil && *pt.AuthorizedDate != "" {
			sets = append(sets, "transacted_on = ?")
			args = append(args, *pt.AuthorizedDate)
		} else {
			sets = append(sets, "transacted_on = NULL")
		}
	}
	if !hasEditedField(existing.UserEditedFields, "amount_minor") {
		sets = append(sets, "amount_minor = ?", "currency = ?", "original_amount_minor = ?", "original_currency = ?", "needs_review = ?", "review_reason = ?", "fx_rate = ''")
		args = append(args, amt, cur, nullInt64(origAmt), origCur, needsReview, reviewReason)
	}
	if !hasEditedField(existing.UserEditedFields, "payee") {
		sets = append(sets, "payee = ?")
		args = append(args, pt.Payee)
	}
	if !hasEditedField(existing.UserEditedFields, "memo") {
		sets = append(sets, "memo = ?")
		args = append(args, pt.Memo)
	}
	sets = append(sets, "pending = ?")
	if pt.Pending {
		args = append(args, 1)
	} else {
		args = append(args, 0)
	}
	if revive {
		sets = append(sets, "deleted_at = NULL", "deleted_by = ''")
	}
	args = append(args, existing.ID)
	_, err := tx.ExecContext(ctx, `UPDATE transactions SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...)
	if err != nil {
		return 0, mapErr(err)
	}
	return 1, nil
}

func applyModifiedPlaidTx(ctx context.Context, tx *sql.Tx, accountID int64, pt domain.PlaidTransaction, now string) (int, error) {
	existing, found, err := getPlaidRowByPlaidID(ctx, tx, accountID, pt.PlaidTransactionID)
	if err != nil {
		return 0, err
	}
	if !found || existing.DeletedAt.Valid {
		return 0, nil
	}
	amt, cur, origAmt, origCur, needsReview, reviewReason := plaidCurrencyFields(pt)

	// Reopen review when a resolved original amount changes.
	if existing.OriginalCurrency != "" && existing.NeedsReview == 0 && existing.OriginalAmount.Valid {
		if existing.OriginalAmount.Int64 != pt.AmountMinor {
			needsReview = 1
			reviewReason = "bank amount changed"
			amt = existing.AmountMinor
			origAmt = sql.NullInt64{Int64: pt.AmountMinor, Valid: true}
			origCur = existing.OriginalCurrency
		}
	}

	sets := []string{"updated_at = ?"}
	args := []any{now}
	if !hasEditedField(existing.UserEditedFields, "posted_on") {
		sets = append(sets, "posted_on = ?")
		args = append(args, pt.Date)
	}
	if !hasEditedField(existing.UserEditedFields, "transacted_on") {
		if pt.AuthorizedDate != nil && *pt.AuthorizedDate != "" {
			sets = append(sets, "transacted_on = ?")
			args = append(args, *pt.AuthorizedDate)
		} else {
			sets = append(sets, "transacted_on = NULL")
		}
	}
	if !hasEditedField(existing.UserEditedFields, "amount_minor") {
		sets = append(sets, "amount_minor = ?", "currency = ?", "original_amount_minor = ?", "original_currency = ?", "needs_review = ?", "review_reason = ?")
		args = append(args, amt, cur, nullInt64(origAmt), origCur, needsReview, reviewReason)
	} else {
		// If resolved and bank amount changed case handled above set needsReview but we must not overwrite amount_minor; adjust
		if existing.OriginalCurrency != "" && existing.OriginalAmount.Valid && existing.OriginalAmount.Int64 != pt.AmountMinor {
			sets = append(sets, "original_amount_minor = ?", "needs_review = 1", "review_reason = ?")
			args = append(args, pt.AmountMinor, "bank amount changed")
		}
	}
	if !hasEditedField(existing.UserEditedFields, "payee") {
		sets = append(sets, "payee = ?")
		args = append(args, pt.Payee)
	}
	if !hasEditedField(existing.UserEditedFields, "memo") {
		sets = append(sets, "memo = ?")
		args = append(args, pt.Memo)
	}
	sets = append(sets, "pending = ?")
	if pt.Pending {
		args = append(args, 1)
	} else {
		args = append(args, 0)
	}
	args = append(args, existing.ID)
	_, err = tx.ExecContext(ctx, `UPDATE transactions SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...)
	if err != nil {
		return 0, mapErr(err)
	}
	return 1, nil
}

func applyRemovedPlaidTx(ctx context.Context, tx *sql.Tx, accountID int64, plaidTxID string, now string) (int, error) {
	existing, found, err := getPlaidRowByPlaidID(ctx, tx, accountID, plaidTxID)
	if err != nil {
		return 0, err
	}
	if !found {
		return 0, nil
	}
	if existing.DeletedBy == "user" {
		return 0, nil
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE transactions SET deleted_at = ?, deleted_by = 'bank', updated_at = ?
		WHERE id = ?`, now, now, existing.ID)
	if err != nil {
		return 0, mapErr(err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

func nullInt64(n sql.NullInt64) any {
	if !n.Valid {
		return nil
	}
	return n.Int64
}
