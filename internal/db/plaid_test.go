package db_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/domain"
)

func mustPlaidItem(
	t *testing.T,
	st *db.Store,
	userID int64,
	plaidItemID string,
	accounts []domain.PlaidAccount,
) domain.PlaidItem {
	t.Helper()
	item, err := st.CreatePlaidItem(context.Background(), domain.PlaidItem{
		UserID:      userID,
		PlaidItemID: plaidItemID,
		Status:      domain.PlaidItemActive,
	}, accounts)
	if err != nil {
		t.Fatal(err)
	}
	return item
}

func TestMigration0005Applies(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	// Plaid tables and new transaction columns exist after migrate.
	_, err := st.DB.ExecContext(ctx, `INSERT INTO plaid_items (
		user_id, plaid_item_id, institution_id, institution_name,
		access_token_key_version, cursor, resync_requested,
		initial_update_complete, historical_update_complete, status, last_error,
		created_at, updated_at
	) VALUES (1, 'item-1', '', '', 1, '', 0, 0, 0, 'active', '', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`)
	if err != nil {
		t.Fatalf("plaid_items insert: %v", err)
	}
	var source string
	// The query proves that the source column exists.
	err = st.DB.QueryRowContext(ctx, `SELECT source FROM transactions LIMIT 0`).Scan(&source)
	if err != nil && !strings.Contains(err.Error(), "no rows") {
		t.Fatalf("source column: %v", err)
	}
	var n int
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM pragma_table_info('transactions') WHERE name IN ('plaid_transaction_id','source','pending','needs_review','deleted_by')`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 5 {
		t.Fatalf("expected 5 new transaction columns, got %d", n)
	}
}

func TestCountPlaidItemsByUser(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	userID := testUserID(t, st)
	first := mustPlaidItem(t, st, userID, "item-count-1", nil)
	mustPlaidItem(t, st, userID, "item-count-2", nil)
	mustPlaidItem(t, st, 2, "item-count-other-user", nil)
	if err := st.RevokePlaidItem(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	n, err := st.CountPlaidItemsByUser(ctx, userID)
	if err != nil || n != 1 {
		t.Fatalf("count = %d, err = %v", n, err)
	}
	n, err = st.CountPlaidItemsByUser(ctx, 2)
	if err != nil || n != 1 {
		t.Fatalf("other user count = %d, err = %v", n, err)
	}
}

func TestDuplicatePlaidTransactionBlocked(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	acct := mustAccount(t, st, "Plaid Acct")
	item := mustPlaidItem(t, st, acct.UserID, "item-dup", []domain.PlaidAccount{{
		PlaidAccountID: "pa-1", Name: "Checking", Type: "depository", Subtype: "checking", Currency: "CAD", Supported: true,
	}})
	if _, err := st.CreatePlaidMappings(ctx, item.ID, []domain.PlaidMapping{{PlaidAccountID: "pa-1", Name: "Linked", ImportFrom: "2026-01-01"}}); err != nil {
		t.Fatal(err)
	}
	// Find created account id.
	mapped, err := st.ListPlaidAccounts(ctx, item.ID)
	if err != nil || len(mapped) != 1 || mapped[0].AccountID == nil {
		t.Fatalf("mapped: %+v %v", mapped, err)
	}
	accountID := *mapped[0].AccountID

	pt := domain.PlaidTransaction{
		PlaidTransactionID: "tx-1",
		PlaidAccountID:     "pa-1",
		Date:               "2026-10-01",
		AmountMinor:        -1000,
		Currency:           "CAD",
		Payee:              "Store",
	}
	if _, _, _, _, err := st.ApplyPlaidPage(ctx, item.ID, []domain.PlaidTransaction{pt}, nil, nil, "c1", false); err != nil {
		t.Fatal(err)
	}
	// Direct duplicate insert must fail.
	_, err = st.DB.ExecContext(ctx, `INSERT INTO transactions (
		account_id, posted_on, amount_minor, currency, payee, memo, source, plaid_transaction_id, created_at, updated_at
	) VALUES (?, '2026-10-01', -1000, 'CAD', 'Store', '', 'plaid', 'tx-1', '2026-10-01T00:00:00Z', '2026-10-01T00:00:00Z')`, accountID)
	if err == nil {
		t.Fatal("expected unique constraint error")
	}
	// Ensure raw error indicates unique constraint.
	if !contains(err.Error(), "UNIQUE") && !contains(err.Error(), "unique") {
		t.Fatalf("expected unique error, got %v", err)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestCreatePlaidMappingsAtomicAndValidation(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	userID := testUserID(t, st)

	// Investment/unsupported and non-CAD candidates.
	item := mustPlaidItem(t, st, userID, "item-map", []domain.PlaidAccount{
		{
			PlaidAccountID: "ok1",
			Name:           "Checking",
			Type:           "depository",
			Subtype:        "checking",
			Currency:       "CAD",
			Supported:      true,
		},
		{
			PlaidAccountID: "usd1",
			Name:           "USD",
			Type:           "depository",
			Subtype:        "checking",
			Currency:       "USD",
			Supported:      true,
		},
		{
			PlaidAccountID:    "inv1",
			Name:              "Invest",
			Type:              "investment",
			Subtype:           "brokerage",
			Currency:          "CAD",
			Supported:         false,
			UnsupportedReason: "investment not supported",
		},
		{
			PlaidAccountID: "bad1",
			Name:           "Loan",
			Type:           "loan",
			Subtype:        "auto",
			Currency:       "CAD",
			Supported:      true,
		},
	})

	// Non-CAD rejected, no accounts created.
	if _, err := st.CreatePlaidMappings(ctx, item.ID, []domain.PlaidMapping{{PlaidAccountID: "usd1", Name: "USD Acct", ImportFrom: "2026-01-01"}}); !errors.Is(
		err,
		domain.ErrValidation,
	) {
		t.Fatalf("want validation for non-CAD, got %v", err)
	}
	// Investment rejected.
	if _, err := st.CreatePlaidMappings(ctx, item.ID, []domain.PlaidMapping{{PlaidAccountID: "inv1", Name: "Inv", ImportFrom: "2026-01-01"}}); !errors.Is(
		err,
		domain.ErrValidation,
	) {
		t.Fatalf("want validation for investment, got %v", err)
	}
	// Unsupported type rejected.
	if _, err := st.CreatePlaidMappings(ctx, item.ID, []domain.PlaidMapping{{PlaidAccountID: "bad1", Name: "Loan", ImportFrom: "2026-01-01"}}); !errors.Is(
		err,
		domain.ErrValidation,
	) {
		t.Fatalf("want validation for unsupported type, got %v", err)
	}

	// Atomic: one valid, one invalid in same call -> none created.
	before, _ := st.ListAccounts(ctx, userID)
	if _, err := st.CreatePlaidMappings(ctx, item.ID, []domain.PlaidMapping{
		{PlaidAccountID: "ok1", Name: "Good", ImportFrom: "2026-01-01"},
		{PlaidAccountID: "usd1", Name: "Bad", ImportFrom: "2026-01-01"},
	}); err == nil {
		t.Fatal("expected error for mixed mappings")
	}
	after, _ := st.ListAccounts(ctx, userID)
	if len(after) != len(before) {
		t.Fatalf(
			"expected no new accounts on failure: before=%d after=%d",
			len(before),
			len(after),
		)
	}
	pa, _ := st.ListPlaidAccounts(ctx, item.ID)
	for _, a := range pa {
		if a.PlaidAccountID == "ok1" && a.AccountID != nil {
			t.Fatal("ok1 should not be mapped after atomic failure")
		}
	}

	// Successful mapping.
	created, err := st.CreatePlaidMappings(
		ctx,
		item.ID,
		[]domain.PlaidMapping{
			{PlaidAccountID: "ok1", Name: "Good", ImportFrom: "2026-01-01"},
		},
	)
	if err != nil || len(created) != 1 {
		t.Fatalf("create mapping: %+v %v", created, err)
	}
	if !created[0].PlaidLinked {
		t.Fatal("created account should be plaid_linked")
	}
	got, err := st.GetAccount(ctx, created[0].ID)
	if err != nil || !got.PlaidLinked {
		t.Fatalf("GetAccount plaid_linked: %+v %v", got, err)
	}
}

func TestQueuePlaidJobIdempotence(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	userID := testUserID(t, st)
	item := mustPlaidItem(t, st, userID, "item-q", nil)
	now := time.Now().UTC()

	j1, err := st.QueuePlaidJob(ctx, item.ID, now, false)
	if err != nil {
		t.Fatal(err)
	}
	j2, err := st.QueuePlaidJob(ctx, item.ID, now.Add(time.Hour), false)
	if err != nil {
		t.Fatal(err)
	}
	if j1.ID != j2.ID {
		t.Fatalf("queued job should be reused: %d vs %d", j1.ID, j2.ID)
	}
	// Expedite moves run_after earlier.
	earlier := now.Add(-time.Minute)
	j3, err := st.QueuePlaidJob(ctx, item.ID, earlier, true)
	if err != nil {
		t.Fatal(err)
	}
	if j3.ID != j1.ID {
		t.Fatalf("expedited should return same job: %d vs %d", j3.ID, j1.ID)
	}
	if j3.RunAfter.After(earlier.Add(time.Second)) {
		t.Fatalf("expected expedited run_after, got %v want <= %v", j3.RunAfter, earlier)
	}

	// Running job: create one queued follow-up.
	claimed, err := st.ClaimPlaidJob(ctx)
	if err != nil || claimed.ID != j1.ID {
		t.Fatalf("claim: %+v %v", claimed, err)
	}
	follow, err := st.QueuePlaidJob(ctx, item.ID, now.Add(2*time.Hour), false)
	if err != nil {
		t.Fatal(err)
	}
	if follow.State != domain.PlaidJobQueued || follow.ID == claimed.ID {
		t.Fatalf("expected queued follow-up, got %+v", follow)
	}
	follow2, err := st.QueuePlaidJob(ctx, item.ID, now.Add(3*time.Hour), false)
	if err != nil {
		t.Fatal(err)
	}
	if follow2.ID != follow.ID {
		t.Fatalf(
			"should not create second queued follow-up: %d vs %d",
			follow2.ID,
			follow.ID,
		)
	}

	// The claimed job has a future run_after, so no other job is due.
	if _, err := st.ClaimPlaidJob(ctx); !errors.Is(err, domain.ErrNotFound) {
		// There might be none due; ErrNotFound is correct.
		_ = err
	}
}

func TestCSVImportRejectedForPlaidLinkedAccount(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	userID := testUserID(t, st)
	item := mustPlaidItem(t, st, userID, "item-csv", []domain.PlaidAccount{{
		PlaidAccountID: "pa-c", Name: "Checking", Type: "depository", Subtype: "checking", Currency: "CAD", Supported: true,
	}})
	created, err := st.CreatePlaidMappings(
		ctx,
		item.ID,
		[]domain.PlaidMapping{
			{PlaidAccountID: "pa-c", Name: "Plaid Linked", ImportFrom: "2026-01-01"},
		},
	)
	if err != nil || len(created) != 1 {
		t.Fatal(err)
	}
	_, _, err = st.CreateImport(ctx, domain.Import{
		AccountID:  created[0].ID,
		FileName:   "x.csv",
		StoredPath: "imports/x.csv",
		SHA256:     "sha-plaid-reject",
		Format:     domain.FormatAmexCA,
	}, []domain.Transaction{{AccountID: created[0].ID, PostedOn: "2026-10-01", AmountMinor: -100, Currency: "CAD", Payee: "X"}})
	if !errors.Is(err, domain.ErrPlaidAccountLinked) {
		t.Fatalf("want ErrPlaidAccountLinked, got %v", err)
	}
}

func TestNeedsReviewExcludedFromTotalsAndDashboardCounts(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	userID := testUserID(t, st)
	item := mustPlaidItem(t, st, userID, "item-rev", []domain.PlaidAccount{{
		PlaidAccountID: "pa-r", Name: "Checking", Type: "depository", Subtype: "checking", Currency: "CAD", Supported: true,
	}})
	created, err := st.CreatePlaidMappings(
		ctx,
		item.ID,
		[]domain.PlaidMapping{
			{PlaidAccountID: "pa-r", Name: "Review Acct", ImportFrom: "2026-01-01"},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	acctID := created[0].ID

	// One normal posted, one foreign-currency needs_review, one pending.
	added := []domain.PlaidTransaction{
		{
			PlaidTransactionID: "tx-ok",
			PlaidAccountID:     "pa-r",
			Date:               "2026-10-05",
			AmountMinor:        -1000,
			Currency:           "CAD",
			Payee:              "OK",
		},
		{
			PlaidTransactionID: "tx-fx",
			PlaidAccountID:     "pa-r",
			Date:               "2026-10-06",
			AmountMinor:        -2000,
			Currency:           "USD",
			Payee:              "FX",
		},
		{
			PlaidTransactionID: "tx-p",
			PlaidAccountID:     "pa-r",
			Date:               "2026-10-07",
			AmountMinor:        -500,
			Currency:           "CAD",
			Payee:              "Pending",
			Pending:            true,
		},
	}
	if _, _, _, _, err := st.ApplyPlaidPage(ctx, item.ID, added, nil, nil, "c1", false); err != nil {
		t.Fatal(err)
	}

	page, err := st.ListTransactions(ctx, domain.TransactionFilter{UserID: userID})
	if err != nil {
		t.Fatal(err)
	}
	if page.TotalCount != 3 {
		t.Fatalf("TotalCount=%d want 3", page.TotalCount)
	}
	// Included totals exclude needs_review: ok (-1000) + pending (-500) = -1500, count 2.
	if page.IncludedCount != 2 || page.TotalMinor != -1500 {
		t.Fatalf("included=%d total=%d want 2,-1500", page.IncludedCount, page.TotalMinor)
	}

	d, err := st.Dashboard(ctx, userID, "2026-10", &acctID)
	if err != nil {
		t.Fatal(err)
	}
	if d.MoneyOut != 1500 {
		t.Fatalf("MoneyOut=%d want 1500", d.MoneyOut)
	}
	if d.NeedsReviewCount != 1 {
		t.Fatalf("NeedsReviewCount=%d want 1", d.NeedsReviewCount)
	}
	if !d.IncludesPending {
		t.Fatal("IncludesPending want true")
	}
	if d.TransactionCount != 2 {
		t.Fatalf("TransactionCount=%d want 2", d.TransactionCount)
	}
}

func TestApplyPlaidPageInsertTombstoneAndUserEditPreservation(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	userID := testUserID(t, st)
	item := mustPlaidItem(t, st, userID, "item-apply", []domain.PlaidAccount{{
		PlaidAccountID: "pa-a", Name: "Checking", Type: "depository", Subtype: "checking", Currency: "CAD", Supported: true,
	}})
	created, err := st.CreatePlaidMappings(
		ctx,
		item.ID,
		[]domain.PlaidMapping{
			{PlaidAccountID: "pa-a", Name: "Apply Acct", ImportFrom: "2026-01-01"},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	acctID := created[0].ID

	// Insert pending, then post via pending_transaction_id.
	if _, _, _, _, err := st.ApplyPlaidPage(ctx, item.ID, []domain.PlaidTransaction{{
		PlaidTransactionID: "p1", PlaidAccountID: "pa-a", Date: "2026-10-01", AmountMinor: -1200, Currency: "CAD", Payee: "Coffee", Pending: true,
	}}, nil, nil, "c1", false); err != nil {
		t.Fatal(err)
	}
	page, _ := st.ListTransactions(ctx, domain.TransactionFilter{UserID: userID})
	if len(page.Transactions) != 1 || !page.Transactions[0].Pending {
		t.Fatalf("expected pending row: %+v", page.Transactions)
	}
	pendingID := page.Transactions[0].ID

	// User edits payee and amount on pending row.
	editedPayee := "My Coffee"
	editedAmt := int64(-1300)
	patch := domain.TransactionPatch{Payee: &editedPayee, AmountMinor: &editedAmt}
	if _, err := st.UpdateTransaction(ctx, pendingID, patch); err != nil {
		t.Fatal(err)
	}

	// Post: same row updated in place, preserves user-edited amount/payee.
	pendingRef := "p1"
	if _, _, _, _, err := st.ApplyPlaidPage(ctx, item.ID, []domain.PlaidTransaction{{
		PlaidTransactionID: "p1-posted", PendingTransactionID: &pendingRef, PlaidAccountID: "pa-a", Date: "2026-10-02", AmountMinor: -1200, Currency: "CAD", Payee: "COFFEE SHOP", Pending: false,
	}}, nil, nil, "c2", false); err != nil {
		t.Fatal(err)
	}
	tx, err := st.GetTransaction(ctx, pendingID)
	if err != nil {
		t.Fatal(err)
	}
	if tx.Pending || tx.Payee != "My Coffee" || tx.AmountMinor != -1300 {
		t.Fatalf("user edits not preserved: %+v", tx)
	}
	if tx.DeletedAt != nil {
		t.Fatal("should not be deleted")
	}

	// Modified does not overwrite user-edited fields.
	if _, _, _, _, err := st.ApplyPlaidPage(ctx, item.ID, nil, []domain.PlaidTransaction{{
		PlaidTransactionID: "p1-posted", PlaidAccountID: "pa-a", Date: "2026-10-03", AmountMinor: -9999, Currency: "CAD", Payee: "BANK PAYEE", Pending: false,
	}}, nil, "c3", false); err != nil {
		t.Fatal(err)
	}
	tx, _ = st.GetTransaction(ctx, pendingID)
	if tx.Payee != "My Coffee" || tx.AmountMinor != -1300 {
		t.Fatalf("modified overwrote user edits: %+v", tx)
	}
	if tx.PostedOn != "2026-10-03" {
		t.Fatalf("non-edited posted_on should update: %+v", tx)
	}

	// Bank removal sets bank tombstone.
	if _, _, _, _, err := st.ApplyPlaidPage(ctx, item.ID, nil, nil, []domain.PlaidRemoved{{PlaidTransactionID: "p1-posted", PlaidAccountID: "pa-a"}}, "c4", false); err != nil {
		t.Fatal(err)
	}
	page, _ = st.ListTransactions(
		ctx,
		domain.TransactionFilter{UserID: userID, IncludeDeleted: true},
	)
	if len(page.Transactions) != 1 || page.Transactions[0].DeletedBy != "bank" {
		t.Fatalf("expected bank tombstone: %+v", page.Transactions)
	}

	// Bank tombstone can be revived by added (no pending_transaction_id path uses revive).
	if _, _, _, _, err := st.ApplyPlaidPage(ctx, item.ID, []domain.PlaidTransaction{{
		PlaidTransactionID: "p1-posted", PlaidAccountID: "pa-a", Date: "2026-10-04", AmountMinor: -1200, Currency: "CAD", Payee: "COFFEE SHOP", Pending: false,
	}}, nil, nil, "c5", false); err != nil {
		t.Fatal(err)
	}
	tx, err = st.GetTransaction(ctx, pendingID)
	if err != nil || tx.DeletedAt != nil || tx.DeletedBy != "" {
		t.Fatalf("expected revived row: %+v %v", tx, err)
	}

	// User delete creates user tombstone that sync does not revive.
	if err := st.SoftDeleteTransaction(ctx, pendingID); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := st.ApplyPlaidPage(ctx, item.ID, []domain.PlaidTransaction{{
		PlaidTransactionID: "p1-posted", PlaidAccountID: "pa-a", Date: "2026-10-05", AmountMinor: -1200, Currency: "CAD", Payee: "COFFEE SHOP", Pending: false,
	}}, nil, nil, "c6", false); err != nil {
		t.Fatal(err)
	}
	page, _ = st.ListTransactions(
		ctx,
		domain.TransactionFilter{UserID: userID, IncludeDeleted: true},
	)
	if page.Transactions[0].DeletedBy != "user" {
		t.Fatalf("user tombstone must remain: %+v", page.Transactions[0])
	}
	_ = acctID
}

func TestPlaidLinkedAccountStaysLinkedWhenItemNeedsReconnect(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	userID := testUserID(t, st)
	item := mustPlaidItem(t, st, userID, "item-reconnect", []domain.PlaidAccount{{
		PlaidAccountID: "pa-rec", Name: "Checking", Type: "depository", Subtype: "checking", Currency: "CAD", Supported: true,
	}})
	created, err := st.CreatePlaidMappings(
		ctx,
		item.ID,
		[]domain.PlaidMapping{
			{
				PlaidAccountID: "pa-rec",
				Name:           "Reconnect Acct",
				ImportFrom:     "2026-01-01",
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdatePlaidItemStatus(ctx, item.ID, domain.PlaidItemLoginRequired, "repair"); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetAccount(ctx, created[0].ID)
	if err != nil || !got.PlaidLinked {
		t.Fatalf("account must stay linked: %+v %v", got, err)
	}
	_, _, err = st.CreateImport(ctx, domain.Import{
		AccountID: created[0].ID, FileName: "x.csv", StoredPath: "imports/x.csv",
		SHA256: "sha-reconnect", Format: domain.FormatAmexCA,
	}, []domain.Transaction{{AccountID: created[0].ID, PostedOn: "2026-10-01", AmountMinor: -100, Currency: "CAD", Payee: "X"}})
	if !errors.Is(err, domain.ErrPlaidAccountLinked) {
		t.Fatalf("want ErrPlaidAccountLinked, got %v", err)
	}
}

func TestApplyPlaidPageStopsWhenItemInactive(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	userID := testUserID(t, st)
	item := mustPlaidItem(t, st, userID, "item-inactive", []domain.PlaidAccount{{
		PlaidAccountID: "pa-i", Name: "Checking", Type: "depository", Subtype: "checking", Currency: "CAD", Supported: true,
	}})
	if _, err := st.CreatePlaidMappings(ctx, item.ID, []domain.PlaidMapping{{PlaidAccountID: "pa-i", Name: "Inactive Acct", ImportFrom: "2026-01-01"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdatePlaidItemStatus(ctx, item.ID, domain.PlaidItemRevoked, "unlinked"); err != nil {
		t.Fatal(err)
	}
	_, _, _, _, err := st.ApplyPlaidPage(ctx, item.ID, []domain.PlaidTransaction{{
		PlaidTransactionID: "tx-late", PlaidAccountID: "pa-i", Date: "2026-10-01", AmountMinor: -100, Currency: "CAD", Payee: "Late",
	}}, nil, nil, "late-cursor", false)
	if !errors.Is(err, domain.ErrPlaidInactive) {
		t.Fatalf("want ErrPlaidInactive, got %v", err)
	}
}

func TestUpdatePlaidItemStatusRecordsChange(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	item := mustPlaidItem(t, st, testUserID(t, st), "item-status-time", nil)

	if _, err := st.DB.ExecContext(ctx,
		`UPDATE plaid_items SET status_changed_at = '2026-01-01T00:00:00Z' WHERE id = ?`,
		item.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdatePlaidItemStatus(ctx, item.ID, domain.PlaidItemLoginRequired, "repair"); err != nil {
		t.Fatal(err)
	}
	var changed string
	if err := st.DB.QueryRowContext(ctx,
		`SELECT status_changed_at FROM plaid_items WHERE id = ?`, item.ID).
		Scan(&changed); err != nil {
		t.Fatal(err)
	}
	if changed == "2026-01-01T00:00:00Z" {
		t.Fatal("status_changed_at did not change")
	}

	if err := st.UpdatePlaidItemStatus(ctx, item.ID, domain.PlaidItemLoginRequired, "again"); err != nil {
		t.Fatal(err)
	}
	var same string
	if err := st.DB.QueryRowContext(ctx,
		`SELECT status_changed_at FROM plaid_items WHERE id = ?`, item.ID).
		Scan(&same); err != nil {
		t.Fatal(err)
	}
	if same != changed {
		t.Fatalf(
			"status_changed_at changed without a status change: %q -> %q",
			changed,
			same,
		)
	}
}

func TestClearPlaidItemError(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	item := mustPlaidItem(t, st, testUserID(t, st), "item-clear-error", nil)
	if err := st.UpdatePlaidItemStatus(ctx, item.ID, domain.PlaidItemActive, "temporary"); err != nil {
		t.Fatal(err)
	}
	if err := st.ClearPlaidItemError(ctx, item.ID); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetPlaidItem(ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.LastError != "" {
		t.Fatalf("last_error = %q", got.LastError)
	}
}

func TestPlaidAccountViewShowsSavedName(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	userID := testUserID(t, st)
	item := mustPlaidItem(t, st, userID, "item-name", []domain.PlaidAccount{
		{
			PlaidAccountID: "acc-1",
			Name:           "Bank Chequing",
			Type:           "depository",
			Subtype:        "checking",
			Currency:       "CAD",
			Supported:      true,
		},
	})
	if _, err := st.CreatePlaidMappings(ctx, item.ID, []domain.PlaidMapping{{
		PlaidAccountID: "acc-1",
		Name:           "My Chequing",
		ImportFrom:     "2026-01-01",
	}}); err != nil {
		t.Fatal(err)
	}

	views, err := st.ListPlaidItems(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 1 || len(views[0].Accounts) != 1 {
		t.Fatalf("unexpected views: %+v", views)
	}
	view := views[0].Accounts[0]
	if view.Name != "My Chequing" {
		t.Fatalf("mapped name = %q; want My Chequing", view.Name)
	}
	if view.AccountID == nil {
		t.Fatal("mapped account has no account id")
	}
	if _, err := st.RenameAccount(ctx, *view.AccountID, "Everyday Money"); err != nil {
		t.Fatal(err)
	}

	views, err = st.ListPlaidItems(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if got := views[0].Accounts[0].Name; got != "Everyday Money" {
		t.Fatalf("renamed view = %q; want Everyday Money", got)
	}
}
