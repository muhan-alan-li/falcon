package plaid

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

func (s *Service) QueueSync(
	ctx context.Context,
	itemID int64,
	expedite bool,
) (domain.PlaidSyncJob, error) {
	if !s.Available() {
		return domain.PlaidSyncJob{}, errNotConfigured("plaid is not available")
	}
	runAfter, err := s.queueRunAfter(ctx, itemID)
	if err != nil {
		return domain.PlaidSyncJob{}, err
	}
	job, err := s.Store.QueuePlaidJob(ctx, itemID, runAfter, expedite)
	if err != nil {
		return domain.PlaidSyncJob{}, err
	}
	if s.Wake != nil {
		s.Wake()
	}
	return job, nil
}

func (s *Service) queueRunAfter(ctx context.Context, itemID int64) (time.Time, error) {
	runAfter := time.Now().UTC()
	lastStart, err := s.Store.LatestPlaidJobStart(ctx, itemID)
	if err != nil {
		return time.Time{}, err
	}
	if lastStart != nil {
		min := lastStart.UTC().Add(syncFloor)
		if min.After(runAfter) {
			runAfter = min
		}
	}
	return runAfter, nil
}

// DecryptItemToken decrypts the access token for an Item.
func (s *Service) SyncItem(
	ctx context.Context,
	itemID int64,
) (added, modified, removed, skipped int, err error) {
	if !s.Available() {
		return 0, 0, 0, 0, errNotConfigured("plaid is not available")
	}
	start := time.Now()
	item, accounts, err := s.Store.GetPlaidSyncContext(ctx, itemID)
	if err != nil {
		return 0, 0, 0, 0, err
	}

	mappedCount := 0
	accountCurrency := map[string]string{}
	for _, a := range accounts {
		if a.AccountID != nil {
			mappedCount++
		}
		accountCurrency[a.PlaidAccountID] = strings.ToUpper(strings.TrimSpace(a.Currency))
	}
	if mappedCount == 0 {
		s.logSync(item, 0, 0, 0, 0, time.Since(start), "no mapped accounts")
		return 0, 0, 0, 0, nil
	}
	if item.Status != domain.PlaidItemActive || len(item.AccessTokenEnc) == 0 {
		return 0, 0, 0, 0, noRetry(fmt.Errorf("item is not active"))
	}

	token, err := s.DecryptItemToken(item)
	if err != nil {
		_ = s.Store.UpdatePlaidItemStatus(
			ctx,
			itemID,
			domain.PlaidItemError,
			"the access token cannot be read",
		)
		return 0, 0, 0, 0, noRetry(err)
	}

	if item.ResyncRequested {
		if err := s.Store.ResetPlaidCursor(ctx, itemID); err != nil {
			return 0, 0, 0, 0, retryable(err)
		}
		item.Cursor = ""
		item.SyncLoopCursor = nil
		item.ResyncRequested = false
	}

	cursor := item.Cursor
	if item.SyncLoopCursor != nil {
		cursor = *item.SyncLoopCursor
	}

	for {
		current, err := s.Store.GetPlaidItem(ctx, itemID)
		if err != nil {
			return added, modified, removed, skipped, retryable(err)
		}
		if current.Status != domain.PlaidItemActive {
			s.logSync(
				item,
				added,
				modified,
				removed,
				skipped,
				time.Since(start),
				"stopped: item not active",
			)
			return added, modified, removed, skipped, noRetry(
				fmt.Errorf("item is not active"),
			)
		}

		page, err := s.Client.SyncTransactions(ctx, token, cursor, syncPageCount, true)
		if err != nil {
			return added, modified, removed, skipped, s.handleSyncError(
				ctx,
				itemID,
				cursor,
				err,
			)
		}

		if page.HasMore && current.SyncLoopCursor == nil {
			loop := cursor
			if err := s.Store.SetPlaidSyncLoopCursor(ctx, itemID, &loop); err != nil {
				return added, modified, removed, skipped, retryable(err)
			}
		}

		addedRows, modRows, remRows, err := convertSyncPage(page, accountCurrency)
		if err != nil {
			_ = s.Store.UpdatePlaidItemStatus(
				ctx,
				itemID,
				domain.PlaidItemError,
				"could not parse a Plaid amount",
			)
			return added, modified, removed, skipped, noRetry(err)
		}
		a, m, r, sk, err := s.Store.ApplyPlaidPage(
			ctx,
			itemID,
			addedRows,
			modRows,
			remRows,
			page.NextCursor,
			page.HasMore,
		)
		if err != nil {
			if errors.Is(err, domain.ErrPlaidInactive) {
				return added, modified, removed, skipped, noRetry(err)
			}
			return added, modified, removed, skipped, retryable(err)
		}
		added += a
		modified += m
		removed += r
		skipped += sk

		if !page.HasMore {
			break
		}
		cursor = page.NextCursor
	}

	if err := s.Store.ClearPlaidItemError(ctx, itemID); err != nil && s.logf != nil {
		s.logf("plaid clear item error failed: item=%d err=%v", itemID, err)
	}
	s.refreshAfterSync(ctx, itemID)
	s.logSync(item, added, modified, removed, skipped, time.Since(start), "ok")
	return added, modified, removed, skipped, nil
}

func (s *Service) refreshAfterSync(ctx context.Context, itemID int64) {
	item, err := s.Store.GetPlaidItem(ctx, itemID)
	if err != nil {
		return
	}
	token, err := s.DecryptItemToken(item)
	if err != nil {
		return
	}

	if shouldRefreshItem(item.LastItemCheckAt) {
		resp, err := s.Client.GetItem(ctx, token)
		if err != nil {
			s.logf("plaid item check failed: item=%d err=%v", itemID, err)
		} else {
			s.applyItemError(ctx, item, resp.Item.Error)
			var lastChecked, lastFailed *string
			if resp.Status != nil && resp.Status.Transactions != nil {
				lastChecked = formatPlaidTime(resp.Status.Transactions.LastSuccessfulUpdate)
				lastFailed = formatPlaidTime(resp.Status.Transactions.LastFailedUpdate)
			}
			_ = s.Store.SetPlaidItemChecked(ctx, itemID, checkedTime(lastChecked), lastFailed)
		}
	}

	if shouldRefreshAccounts(item.LastAccountsCheckAt) {
		bankAccounts, err := s.Client.GetAccounts(ctx, token)
		if err != nil {
			s.logf("plaid accounts refresh failed: item=%d err=%v", itemID, err)
			return
		}
		candidates := make([]domain.PlaidAccount, 0, len(bankAccounts))
		for _, ba := range bankAccounts {
			candidates = append(candidates, classifyCandidate(ba))
		}
		if err := s.Store.UpsertPlaidCandidates(ctx, itemID, candidates); err != nil {
			s.logf("plaid candidates upsert failed: item=%d err=%v", itemID, err)
			return
		}
		now := time.Now().UTC().Format(time.RFC3339)
		_ = s.Store.SetPlaidAccountsCheck(ctx, itemID, &now)
	}
}

func shouldRefreshItem(lastChecked *string) bool {
	if lastChecked == nil || strings.TrimSpace(*lastChecked) == "" {
		return true
	}
	t, err := time.Parse(time.RFC3339, *lastChecked)
	if err != nil {
		return true
	}
	return time.Since(t) >= itemCheckEvery
}

func shouldRefreshAccounts(lastChecked *string) bool {
	if lastChecked == nil || strings.TrimSpace(*lastChecked) == "" {
		return true
	}
	t, err := time.Parse(time.RFC3339, *lastChecked)
	if err != nil {
		return true
	}
	return time.Since(t) >= accountsCheckEvery
}

func checkedTime(lastChecked *string) *string {
	if lastChecked != nil && strings.TrimSpace(*lastChecked) != "" {
		return lastChecked
	}
	now := time.Now().UTC().Format(time.RFC3339)
	return &now
}

func formatPlaidTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

func convertSyncPage(
	page SyncResponse,
	accountCurrency map[string]string,
) ([]domain.PlaidTransaction, []domain.PlaidTransaction, []domain.PlaidRemoved, error) {
	added := make([]domain.PlaidTransaction, 0, len(page.Added))
	for _, tx := range page.Added {
		pt, err := convertSyncTx(tx, accountCurrency)
		if err != nil {
			return nil, nil, nil, err
		}
		added = append(added, pt)
	}
	modified := make([]domain.PlaidTransaction, 0, len(page.Modified))
	for _, tx := range page.Modified {
		pt, err := convertSyncTx(tx, accountCurrency)
		if err != nil {
			return nil, nil, nil, err
		}
		modified = append(modified, pt)
	}
	removed := make([]domain.PlaidRemoved, 0, len(page.Removed))
	for _, r := range page.Removed {
		removed = append(removed, domain.PlaidRemoved{
			PlaidTransactionID: r.TransactionID,
			PlaidAccountID:     r.AccountID,
		})
	}
	return added, modified, removed, nil
}

func convertSyncTx(
	tx SyncTransaction,
	accountCurrency map[string]string,
) (domain.PlaidTransaction, error) {
	amount, err := ParsePlaidAmount(tx.Amount)
	if err != nil {
		return domain.PlaidTransaction{}, fmt.Errorf(
			"transaction %s: %w",
			tx.TransactionID,
			err,
		)
	}
	currency := strings.ToUpper(strings.TrimSpace(tx.ISOCurrencyCode))
	if currency == "" {
		currency = strings.ToUpper(strings.TrimSpace(tx.UnofficialCurrencyCode))
	}
	if currency == "" {
		currency = strings.ToUpper(strings.TrimSpace(accountCurrency[tx.AccountID]))
	}
	if currency == "" {
		currency = "CAD"
	}
	payee := strings.TrimSpace(tx.MerchantName)
	if payee == "" {
		payee = strings.TrimSpace(tx.Name)
	}
	return domain.PlaidTransaction{
		PlaidTransactionID:   tx.TransactionID,
		PendingTransactionID: tx.PendingTransactionID,
		PlaidAccountID:       tx.AccountID,
		Date:                 tx.Date,
		AuthorizedDate:       tx.AuthorizedDate,
		AmountMinor:          amount,
		Currency:             currency,
		Pending:              tx.Pending,
		Payee:                payee,
		Memo:                 tx.OriginalDescription,
	}, nil
}

func (s *Service) handleSyncError(
	ctx context.Context,
	itemID int64,
	cursor string,
	err error,
) error {
	var pe *PlaidError
	if errors.As(err, &pe) {
		code := strings.ToUpper(pe.ErrorCode)
		if s.logf != nil {
			s.logf(
				"plaid sync error: item=%d code=%s message=%q request_id=%s",
				itemID,
				code,
				pe.ErrorMessage,
				pe.RequestID,
			)
		}
		switch code {
		case "ITEM_LOGIN_REQUIRED":
			_ = s.setItemStatus(
				ctx,
				itemID,
				domain.PlaidItemLoginRequired,
				"bank login needs repair",
			)
			return noRetry(fmt.Errorf("%s", code))
		case "ITEM_NOT_FOUND",
			"USER_PERMISSION_REVOKED",
			"ACCESS_NOT_GRANTED",
			"INVALID_ACCESS_TOKEN":
			_ = s.Store.RevokePlaidItem(ctx, itemID)
			_ = s.Store.DeletePlaidAccounts(ctx, itemID)
			return noRetry(fmt.Errorf("%s", code))
		case "TRANSACTIONS_SYNC_MUTATION_DURING_PAGINATION":
			return retryable(fmt.Errorf("%s", code))
		case "PRODUCT_NOT_READY", "INSTITUTION_DOWN", "RATE_LIMIT_EXCEEDED":
			_ = s.setItemStatus(
				ctx,
				itemID,
				domain.PlaidItemActive,
				displayPlaidError(err, "temporary sync error"),
			)
			return retryable(fmt.Errorf("%s", code))
		}
		// Other Plaid errors may pass. Keep the item active and retry.
		_ = s.setItemStatus(
			ctx,
			itemID,
			domain.PlaidItemActive,
			displayPlaidError(err, "sync failed"),
		)
		return retryable(err)
	}
	// Non-Plaid errors (network, parse, etc.).
	if s.logf != nil {
		s.logf("plaid sync error: item=%d err=%v", itemID, err)
	}
	_ = s.setItemStatus(ctx, itemID, domain.PlaidItemActive, "temporary sync error")
	_ = cursor
	return retryable(err)
}

func (s *Service) logSync(
	item domain.PlaidItem,
	added, modified, removed, skipped int,
	dur time.Duration,
	result string,
) {
	if s.logf == nil {
		return
	}
	s.logf(
		"plaid sync item=%d institution=%q added=%d modified=%d removed=%d skipped=%d duration=%s result=%s",
		item.ID,
		item.InstitutionName,
		added,
		modified,
		removed,
		skipped,
		dur,
		result,
	)
}
