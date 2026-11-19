package db

import (
	"context"
	"database/sql"
	"strings"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

func (s *Store) ApplyPlaidPage(
	ctx context.Context,
	itemID int64,
	added []domain.PlaidTransaction,
	modified []domain.PlaidTransaction,
	removed []domain.PlaidRemoved,
	nextCursor string,
	hasMore bool,
) (addedN, modifiedN, removedN, skippedN int, err error) {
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

func getPlaidRowByPlaidID(
	ctx context.Context,
	tx *sql.Tx,
	accountID int64,
	plaidTxID string,
) (plaidRowState, bool, error) {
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

// plaidAmounts holds the amount columns of a synced row. A row in a currency
// other than CAD keeps the bank amount as the original amount and needs review.
type plaidAmounts struct {
	amount       int64
	currency     string
	origAmount   sql.NullInt64
	origCurrency string
	needsReview  int
	reviewReason string
}

func plaidCurrencyFields(pt domain.PlaidTransaction) plaidAmounts {
	orig := strings.ToUpper(strings.TrimSpace(pt.Currency))
	if orig == "" || orig == "CAD" {
		return plaidAmounts{amount: pt.AmountMinor, currency: "CAD"}
	}
	return plaidAmounts{
		currency:     "CAD",
		origAmount:   sql.NullInt64{Int64: pt.AmountMinor, Valid: true},
		origCurrency: orig,
		needsReview:  1,
		reviewReason: "foreign currency transaction needs CAD amount",
	}
}

func applyAddedPlaidTx(
	ctx context.Context,
	tx *sql.Tx,
	accountID int64,
	pt domain.PlaidTransaction,
	now string,
) (added, skipped int, err error) {
	amt := plaidCurrencyFields(pt)

	if pt.PendingTransactionID != nil && *pt.PendingTransactionID != "" {
		existing, found, e := getPlaidRowByPlaidID(
			ctx,
			tx,
			accountID,
			*pt.PendingTransactionID,
		)
		if e != nil {
			return 0, 0, e
		}
		if found {
			if existing.DeletedBy == "user" {
				// Insert a new posted row.
				return insertPlaidRow(ctx, tx, accountID, pt, amt, false, now)
			}
			// Update in place.
			next, nextFx := amt, ""
			if hasEditedField(existing.UserEditedFields, "amount_minor") {
				next.amount = existing.AmountMinor
				nextFx = existing.FxRate
				next.needsReview = 0
				next.reviewReason = ""
				// Keep original fields and currency as CAD context of resolved row.
				if existing.OriginalAmount.Valid {
					next.origAmount = existing.OriginalAmount
				}
				if existing.OriginalCurrency != "" {
					next.origCurrency = existing.OriginalCurrency
				}
			}
			postedOn := pt.Date
			if hasEditedField(existing.UserEditedFields, "posted_on") {
				// A user-edited date stays. Leave it out of the update.
				postedOn = ""
			}
			transactedOn := pt.AuthorizedDate
			clearTransacted := false
			if hasEditedField(existing.UserEditedFields, "transacted_on") {
				transactedOn = nil
				clearTransacted = false // keep the existing value
			}
			sets := []string{
				"plaid_transaction_id = ?",
				"pending = 0",
				"currency = ?",
				"updated_at = ?",
			}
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
				sets = append(
					sets,
					"amount_minor = ?",
					"original_amount_minor = ?",
					"original_currency = ?",
					"needs_review = ?",
					"review_reason = ?",
					"fx_rate = ?",
				)
				args = append(
					args,
					next.amount,
					nullInt64(next.origAmount),
					next.origCurrency,
					next.needsReview,
					next.reviewReason,
					nextFx,
				)
			} else {
				// Keep the amount and the rate. Clear the review flag.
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
			_, err = tx.ExecContext(
				ctx,
				`UPDATE transactions SET `+strings.Join(sets, ", ")+` WHERE id = ?`,
				args...)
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
			return reviveAndUpdatePlaidRow(ctx, tx, existing, accountID, pt, amt, now)
		}
		// Active: update core fields.
		n, e := updatePlaidCoreFields(ctx, tx, existing, pt, amt, now, false)
		return n, 0, e
	}
	return insertPlaidRow(ctx, tx, accountID, pt, amt, pt.Pending, now)
}

func insertPlaidRow(
	ctx context.Context,
	tx *sql.Tx,
	accountID int64,
	pt domain.PlaidTransaction,
	amt plaidAmounts,
	pending bool,
	now string,
) (added, skipped int, err error) {
	pendingInt := 0
	if pending {
		pendingInt = 1
	}
	_, err = tx.ExecContext(
		ctx,
		`
		INSERT INTO transactions (
			account_id, external_id, posted_on, transacted_on, amount_minor, currency,
			payee, memo, label_id, excluded, deleted_at, deleted_by,
			source_import_id, plaid_transaction_id, source, pending,
			original_amount_minor, original_currency, fx_rate, user_edited_fields,
			needs_review, review_reason, created_at, updated_at
		) VALUES (?, NULL, ?, ?, ?, ?, ?, ?, NULL, 0, NULL, '', NULL, ?, 'plaid', ?, ?, ?, '', '', ?, ?, ?, ?)`,
		accountID,
		pt.Date,
		nullString(pt.AuthorizedDate),
		amt.amount,
		amt.currency,
		pt.Payee,
		pt.Memo,
		pt.PlaidTransactionID,
		pendingInt,
		nullInt64(amt.origAmount),
		amt.origCurrency,
		amt.needsReview,
		amt.reviewReason,
		now,
		now,
	)
	if err != nil {
		// Unique conflict on retry -> treat as modified if exists.
		if isConflictErr(err) {
			ex, found, e := getPlaidRowByPlaidID(
				ctx,
				tx,
				accountID,
				pt.PlaidTransactionID,
			)
			if e != nil {
				return 0, 0, e
			}
			if found {
				if ex.DeletedBy == "user" {
					return 0, 0, nil
				}
				if ex.DeletedBy == "bank" {
					return reviveAndUpdatePlaidRow(
						ctx,
						tx,
						ex,
						accountID,
						pt,
						amt,
						now,
					)
				}
				n, e := updatePlaidCoreFields(ctx, tx, ex, pt, amt, now, false)
				return n, 0, e
			}
		}
		return 0, 0, mapErr(err)
	}
	return 1, 0, nil
}

func reviveAndUpdatePlaidRow(
	ctx context.Context,
	tx *sql.Tx,
	existing plaidRowState,
	accountID int64,
	pt domain.PlaidTransaction,
	amt plaidAmounts,
	now string,
) (added, skipped int, err error) {
	// Revive bank tombstone and update core fields.
	n, e := updatePlaidCoreFields(ctx, tx, existing, pt, amt, now, true)
	return n, 0, e
}

func updatePlaidCoreFields(
	ctx context.Context,
	tx *sql.Tx,
	existing plaidRowState,
	pt domain.PlaidTransaction,
	amt plaidAmounts,
	now string,
	revive bool,
) (int, error) {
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
		sets = append(
			sets,
			"amount_minor = ?",
			"currency = ?",
			"original_amount_minor = ?",
			"original_currency = ?",
			"needs_review = ?",
			"review_reason = ?",
			"fx_rate = ''",
		)
		args = append(
			args,
			amt.amount,
			amt.currency,
			nullInt64(amt.origAmount),
			amt.origCurrency,
			amt.needsReview,
			amt.reviewReason,
		)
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
	_, err := tx.ExecContext(
		ctx,
		`UPDATE transactions SET `+strings.Join(sets, ", ")+` WHERE id = ?`,
		args...)
	if err != nil {
		return 0, mapErr(err)
	}
	return 1, nil
}

func applyModifiedPlaidTx(
	ctx context.Context,
	tx *sql.Tx,
	accountID int64,
	pt domain.PlaidTransaction,
	now string,
) (int, error) {
	existing, found, err := getPlaidRowByPlaidID(ctx, tx, accountID, pt.PlaidTransactionID)
	if err != nil {
		return 0, err
	}
	if !found || existing.DeletedAt.Valid {
		return 0, nil
	}
	amt := plaidCurrencyFields(pt)

	// Reopen review when a resolved original amount changes.
	if existing.OriginalCurrency != "" && existing.NeedsReview == 0 &&
		existing.OriginalAmount.Valid {
		if existing.OriginalAmount.Int64 != pt.AmountMinor {
			amt.needsReview = 1
			amt.reviewReason = "bank amount changed"
			amt.amount = existing.AmountMinor
			amt.origAmount = sql.NullInt64{Int64: pt.AmountMinor, Valid: true}
			amt.origCurrency = existing.OriginalCurrency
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
		sets = append(
			sets,
			"amount_minor = ?",
			"currency = ?",
			"original_amount_minor = ?",
			"original_currency = ?",
			"needs_review = ?",
			"review_reason = ?",
		)
		args = append(
			args,
			amt.amount,
			amt.currency,
			nullInt64(amt.origAmount),
			amt.origCurrency,
			amt.needsReview,
			amt.reviewReason,
		)
	} else {
		// The bank changed the amount of a resolved row. Keep the amount when
		// the user already edited it, and open the review flag again.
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
	_, err = tx.ExecContext(
		ctx,
		`UPDATE transactions SET `+strings.Join(sets, ", ")+` WHERE id = ?`,
		args...)
	if err != nil {
		return 0, mapErr(err)
	}
	return 1, nil
}

func applyRemovedPlaidTx(
	ctx context.Context,
	tx *sql.Tx,
	accountID int64,
	plaidTxID string,
	now string,
) (int, error) {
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
