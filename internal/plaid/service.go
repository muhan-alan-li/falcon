package plaid

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/muhan-alan-li/falcon/internal/config"
	"github.com/muhan-alan-li/falcon/internal/db"
	"github.com/muhan-alan-li/falcon/internal/domain"
)

const (
	clientName         = "Budget"
	clientCountry      = "CA"
	linkDays           = 90
	syncPageCount      = 500
	syncFloor          = 60 * time.Second
	itemCheckEvery     = 5 * time.Minute
	accountsCheckEvery = 24 * time.Hour
)

// Service provides Plaid operations for the app.
type Service struct {
	Store   *db.Store
	Client  Client
	Config  config.Config
	Webhook *WebhookVerifier
	Wake    func()
	logf    func(string, ...any)
}

// NewService creates a Plaid service when Plaid is enabled.
func NewService(st *db.Store, cfg config.Config) (*Service, error) {
	if !cfg.PlaidEnabled {
		return nil, nil
	}
	if err := cfg.PlaidConfigured(); err != nil {
		return nil, err
	}
	client := NewHTTPClient(cfg)
	return &Service{
		Store:   st,
		Client:  client,
		Config:  cfg,
		Webhook: NewWebhookVerifier(client),
		logf:    log.Printf,
	}, nil
}

// Available reports whether the Plaid service is available.
func (s *Service) Available() bool {
	return s != nil && s.Store != nil && s.Client != nil
}

func (s *Service) maxItems() int {
	if s != nil && s.Config.PlaidMaxItems > 0 {
		return s.Config.PlaidMaxItems
	}
	return config.DefaultPlaidMaxItems
}

// CreateLinkToken creates a link token for a new Item.
func (s *Service) CreateLinkToken(ctx context.Context, userID int64) (LinkTokenResponse, error) {
	if !s.Available() {
		return LinkTokenResponse{}, errNotConfigured("plaid is not available")
	}
	n, err := s.Store.CountPlaidItemsByUser(ctx, userID)
	if err != nil {
		return LinkTokenResponse{}, err
	}
	if n >= s.maxItems() {
		return LinkTokenResponse{}, errItemLimit(s.maxItems())
	}
	resp, err := s.Client.CreateLinkToken(ctx, LinkTokenRequest{
		ClientUserID: fmt.Sprintf("budget-user-%d", userID),
	})
	if err != nil {
		return LinkTokenResponse{}, errExchangeFailed(mapPlaidCallError(err, "could not create a link token").Error())
	}
	return resp, nil
}

// Exchange exchanges a public token and stores the Item and candidate accounts.
func (s *Service) Exchange(ctx context.Context, userID int64, publicToken string) (domain.PlaidItem, []domain.PlaidAccount, error) {
	if !s.Available() {
		return domain.PlaidItem{}, nil, errNotConfigured("plaid is not available")
	}
	ex, err := s.Client.ExchangePublicToken(ctx, publicToken)
	if err != nil {
		return domain.PlaidItem{}, nil, errExchangeFailed(displayPlaidError(err, "could not exchange the public token"))
	}
	n, err := s.Store.CountPlaidItemsByUser(ctx, userID)
	if err != nil {
		return domain.PlaidItem{}, nil, err
	}
	if n >= s.maxItems() {
		if rmErr := s.Client.RemoveItem(ctx, ex.AccessToken); rmErr != nil && s.logf != nil {
			s.logf("plaid item limit cleanup failed: %v", rmErr)
		}
		return domain.PlaidItem{}, nil, errItemLimit(s.maxItems())
	}
	itemResp, err := s.Client.GetItem(ctx, ex.AccessToken)
	if err != nil {
		return domain.PlaidItem{}, nil, errExchangeFailed(displayPlaidError(err, "could not read the item"))
	}
	institutionName := ""
	if itemResp.Item.InstitutionID != "" {
		inst, err := s.Client.GetInstitution(ctx, itemResp.Item.InstitutionID)
		if err == nil {
			institutionName = inst.Name
		}
	}
	bankAccounts, err := s.Client.GetAccounts(ctx, ex.AccessToken)
	if err != nil {
		return domain.PlaidItem{}, nil, errExchangeFailed(displayPlaidError(err, "could not read the accounts"))
	}
	enc, err := EncryptAccessToken(s.Config.PlaidTokenKey, ex.AccessToken)
	if err != nil {
		return domain.PlaidItem{}, nil, errNotConfigured("could not protect the access token")
	}

	candidates := make([]domain.PlaidAccount, 0, len(bankAccounts))
	for _, ba := range bankAccounts {
		candidates = append(candidates, classifyCandidate(ba))
	}

	item := domain.PlaidItem{
		UserID:                userID,
		PlaidItemID:           ex.ItemID,
		InstitutionID:         itemResp.Item.InstitutionID,
		InstitutionName:       institutionName,
		AccessTokenEnc:        enc,
		AccessTokenKeyVersion: TokenKeyVersion,
		Status:                domain.PlaidItemActive,
	}
	stored, err := s.Store.CreatePlaidItem(ctx, item, candidates)
	if err != nil {
		return domain.PlaidItem{}, nil, err
	}
	accounts, err := s.Store.ListPlaidAccounts(ctx, stored.ID)
	if err != nil {
		return domain.PlaidItem{}, nil, err
	}
	return stored, accounts, nil
}

func classifyCandidate(ba BankAccount) domain.PlaidAccount {
	currency := strings.ToUpper(strings.TrimSpace(ba.Balances.ISOCurrencyCode))
	if currency == "" {
		currency = strings.ToUpper(strings.TrimSpace(ba.Balances.UnofficialCurrencyCode))
	}
	cand := domain.PlaidAccount{
		PlaidAccountID: ba.AccountID,
		Name:           ba.Name,
		OfficialName:   ba.OfficialName,
		Mask:           ba.Mask,
		Type:           ba.Type,
		Subtype:        ba.Subtype,
		Currency:       currency,
		Supported:      false,
	}

	t := strings.ToLower(strings.TrimSpace(ba.Type))
	st := strings.ToLower(strings.TrimSpace(ba.Subtype))
	supportedType := (t == "depository" && st == "checking") ||
		(t == "depository" && st == "savings") ||
		(t == "credit" && st == "credit card")

	switch {
	case t == "investment":
		cand.UnsupportedReason = "Wealthsimple Invest and Trade are not supported yet. Use CSV import for this account."
	case !supportedType:
		cand.UnsupportedReason = "This account type is not supported."
	case currency == "":
		cand.UnsupportedReason = "The account currency is not available."
	case currency != "CAD":
		cand.UnsupportedReason = "Only CAD accounts are supported."
	default:
		cand.Supported = true
	}
	return cand
}

// ListItems lists the Items of one user.
func (s *Service) ListItems(ctx context.Context, userID int64) ([]domain.PlaidItemView, error) {
	if !s.Available() {
		return nil, errNotConfigured("plaid is not available")
	}
	items, err := s.Store.ListPlaidItems(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, view := range items {
		if !shouldRefreshItem(view.LastCheckedAt) {
			continue
		}
		item, err := s.Store.GetPlaidItem(ctx, view.ID)
		if err != nil {
			continue
		}
		token, err := s.DecryptItemToken(item)
		if err != nil {
			continue
		}
		resp, err := s.Client.GetItem(ctx, token)
		if err != nil {
			s.logf("plaid item check failed: item=%d err=%v", item.ID, err)
			continue
		}
		var lastChecked, lastFailed *string
		if resp.Status != nil && resp.Status.Transactions != nil {
			lastChecked = formatPlaidTime(resp.Status.Transactions.LastSuccessfulUpdate)
			lastFailed = formatPlaidTime(resp.Status.Transactions.LastFailedUpdate)
		}
		lastChecked = checkedTime(lastChecked)
		if err := s.Store.SetPlaidItemChecked(ctx, item.ID, lastChecked, lastFailed); err != nil {
			s.logf("plaid item check store failed: item=%d err=%v", item.ID, err)
		}
	}
	return s.Store.ListPlaidItems(ctx, userID)
}

// MapAccounts creates app accounts for the selected Plaid accounts and queues a sync.
func (s *Service) MapAccounts(ctx context.Context, itemID int64, mappings []domain.PlaidMapping) ([]domain.Account, domain.PlaidSyncJob, error) {
	if !s.Available() {
		return nil, domain.PlaidSyncJob{}, errNotConfigured("plaid is not available")
	}
	if len(mappings) == 0 {
		return nil, domain.PlaidSyncJob{}, domain.Invalid("accounts", "select at least one account")
	}
	item, err := s.Store.GetPlaidItem(ctx, itemID)
	if err != nil {
		return nil, domain.PlaidSyncJob{}, err
	}
	accounts, err := s.Store.ListPlaidAccounts(ctx, itemID)
	if err != nil {
		return nil, domain.PlaidSyncJob{}, err
	}
	byID := map[string]domain.PlaidAccount{}
	for _, a := range accounts {
		byID[a.PlaidAccountID] = a
	}
	today := time.Now().UTC().Format(domain.DateLayout)
	linkDate, err := time.Parse(time.RFC3339, item.CreatedAt.UTC().Format(time.RFC3339))
	if err != nil {
		linkDate = item.CreatedAt
	}
	minImport := linkDate.AddDate(0, 0, -90).Format(domain.DateLayout)

	for _, m := range mappings {
		pa, ok := byID[m.PlaidAccountID]
		if !ok || pa.ItemID != itemID {
			return nil, domain.PlaidSyncJob{}, domain.Invalid("plaid_account_id", "the account does not belong to the item")
		}
		if pa.AccountID != nil {
			return nil, domain.PlaidSyncJob{}, apiErr(ErrCodeAccountExists, http.StatusConflict, "the Plaid account is already mapped")
		}
		if !pa.Supported {
			if strings.EqualFold(pa.Type, "investment") {
				return nil, domain.PlaidSyncJob{}, apiErr(ErrCodeInvestmentUnsupported, http.StatusBadRequest, "Wealthsimple Invest and Trade are not supported yet. Use CSV import for this account.")
			}
			if strings.TrimSpace(pa.Currency) == "" || !strings.EqualFold(pa.Currency, "CAD") {
				return nil, domain.PlaidSyncJob{}, apiErr(ErrCodeCurrencyUnsupported, http.StatusBadRequest, "the account currency must be CAD")
			}
			return nil, domain.PlaidSyncJob{}, apiErr(ErrCodeAccountTypeUnsupported, http.StatusBadRequest, "the account type is not supported")
		}
		if strings.TrimSpace(pa.Currency) != "CAD" {
			return nil, domain.PlaidSyncJob{}, apiErr(ErrCodeCurrencyUnsupported, http.StatusBadRequest, "the account currency must be CAD")
		}
		imp := strings.TrimSpace(m.ImportFrom)
		if err := domain.ValidateDate(imp, "import_from"); err != nil {
			return nil, domain.PlaidSyncJob{}, err
		}
		if imp > today {
			return nil, domain.PlaidSyncJob{}, domain.Invalid("import_from", "import_from must not be after today")
		}
		if imp < minImport {
			return nil, domain.PlaidSyncJob{}, domain.Invalid("import_from", "import_from must not be more than 90 days before the link date")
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
			return nil, domain.PlaidSyncJob{}, domain.Invalid("name", "name is required")
		}
		if len(name) > domain.MaxAccountName {
			return nil, domain.PlaidSyncJob{}, domain.Invalid("name", fmt.Sprintf("name must be at most %d characters", domain.MaxAccountName))
		}
	}

	created, err := s.Store.CreatePlaidMappings(ctx, itemID, mappings)
	if err != nil {
		return nil, domain.PlaidSyncJob{}, mapMappingDBError(err)
	}
	job, err := s.QueueSync(ctx, itemID, true)
	if err != nil {
		return nil, domain.PlaidSyncJob{}, err
	}
	return created, job, nil
}

// UpdateLink creates an update-mode link token for an Item.
func (s *Service) UpdateLink(ctx context.Context, itemID int64) (LinkTokenResponse, error) {
	if !s.Available() {
		return LinkTokenResponse{}, errNotConfigured("plaid is not available")
	}
	item, err := s.Store.GetPlaidItem(ctx, itemID)
	if err != nil {
		return LinkTokenResponse{}, err
	}
	token, err := s.DecryptItemToken(item)
	if err != nil {
		return LinkTokenResponse{}, errUpdateFailed("the item cannot be updated")
	}
	resp, err := s.Client.CreateUpdateLinkToken(ctx, token)
	if err != nil {
		return LinkTokenResponse{}, errUpdateFailed(displayPlaidError(err, "could not create an update link token"))
	}
	return resp, nil
}

// UpdateComplete marks a repaired Item active and queues a sync.
func (s *Service) UpdateComplete(ctx context.Context, itemID int64) (domain.PlaidSyncJob, error) {
	if !s.Available() {
		return domain.PlaidSyncJob{}, errNotConfigured("plaid is not available")
	}
	item, err := s.Store.GetPlaidItem(ctx, itemID)
	if err != nil {
		return domain.PlaidSyncJob{}, err
	}
	if item.Status != domain.PlaidItemLoginRequired && item.Status != domain.PlaidItemError {
		return domain.PlaidSyncJob{}, errUpdateFailed("")
	}
	if err := s.Store.UpdatePlaidItemStatus(ctx, itemID, domain.PlaidItemActive, ""); err != nil {
		return domain.PlaidSyncJob{}, err
	}
	return s.QueueSync(ctx, itemID, true)
}

// Unlink removes the Item at Plaid and revokes it locally.
func (s *Service) Unlink(ctx context.Context, itemID int64) error {
	if !s.Available() {
		return errNotConfigured("plaid is not available")
	}
	item, err := s.Store.GetPlaidItem(ctx, itemID)
	if err != nil {
		return err
	}
	if len(item.AccessTokenEnc) > 0 {
		token, decErr := s.DecryptItemToken(item)
		if decErr == nil {
			if err := s.Client.RemoveItem(ctx, token); err != nil {
				return errRemoveFailed(displayPlaidError(err, "could not remove the item at Plaid"))
			}
		} else {
			// The token cannot be used. Keep the item so the operator can resolve it.
			return errRemoveFailed("the access token cannot be read")
		}
	}
	if err := s.Store.RevokePlaidItem(ctx, itemID); err != nil {
		return err
	}
	_ = s.Store.WaitPlaidJobStop(ctx, itemID, 10*time.Second)
	return s.Store.DeletePlaidAccounts(ctx, itemID)
}

// ResolveTransaction sets the CAD amount for a foreign-currency Plaid transaction.
func (s *Service) ResolveTransaction(ctx context.Context, transactionID, amountMinor int64, fxRate string) (domain.Transaction, error) {
	if !s.Available() {
		return domain.Transaction{}, errNotConfigured("plaid is not available")
	}
	tx, err := s.Store.GetTransaction(ctx, transactionID)
	if err != nil {
		return domain.Transaction{}, err
	}
	if tx.Source != "plaid" || !tx.NeedsReview || strings.TrimSpace(tx.OriginalCurrency) == "" {
		return domain.Transaction{}, errReviewRequired("")
	}
	updated, err := s.Store.ResolvePlaidTransaction(ctx, transactionID, amountMinor, fxRate)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return domain.Transaction{}, errReviewRequired("")
		}
		return domain.Transaction{}, err
	}
	return updated, nil
}

// HandleWebhook processes a verified Plaid webhook.
func (s *Service) HandleWebhook(ctx context.Context, payload Webhook) error {
	if !s.Available() {
		return nil
	}
	if strings.TrimSpace(payload.ItemID) == "" {
		return nil
	}
	item, err := s.Store.GetPlaidItemByPlaidID(ctx, payload.ItemID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		return err
	}

	switch strings.ToUpper(payload.WebhookType) {
	case "TRANSACTIONS":
		return s.handleTransactionsWebhook(ctx, item, payload)
	case "ITEM":
		return s.handleItemWebhook(ctx, item, payload)
	default:
		return nil
	}
}

func (s *Service) handleTransactionsWebhook(ctx context.Context, item domain.PlaidItem, payload Webhook) error {
	switch strings.ToUpper(payload.WebhookCode) {
	case "SYNC_UPDATES_AVAILABLE":
		initial := item.InitialUpdateComplete || payload.InitialUpdateComplete
		historical := item.HistoricalUpdateComplete || payload.HistoricalUpdateComplete
		if err := s.Store.UpdatePlaidItemFlags(ctx, item.ID, initial, historical); err != nil {
			return err
		}
		_, err := s.QueueSync(ctx, item.ID, false)
		return err
	default:
		return nil
	}
}

func (s *Service) handleItemWebhook(ctx context.Context, item domain.PlaidItem, payload Webhook) error {
	code := strings.ToUpper(payload.WebhookCode)
	switch code {
	case "ERROR":
		errCode := ""
		if payload.Error != nil {
			errCode = strings.ToUpper(payload.Error.ErrorCode)
		}
		switch errCode {
		case "ITEM_LOGIN_REQUIRED":
			return s.Store.UpdatePlaidItemStatus(ctx, item.ID, domain.PlaidItemLoginRequired, "bank login needs repair")
		case "ITEM_NOT_FOUND", "USER_PERMISSION_REVOKED", "ACCESS_NOT_GRANTED", "INVALID_ACCESS_TOKEN":
			if err := s.Store.RevokePlaidItem(ctx, item.ID); err != nil {
				return err
			}
			return s.Store.DeletePlaidAccounts(ctx, item.ID)
		case "PENDING_DISCONNECT":
			if err := s.Store.SetPlaidConsentExpiration(ctx, item.ID, stringPtr(payload.ConsentExpirationTime)); err != nil {
				return err
			}
			return s.Store.UpdatePlaidItemStatus(ctx, item.ID, domain.PlaidItemActive, "consent expires soon")
		case "INSTITUTION_DOWN", "RATE_LIMIT_EXCEEDED":
			msg := "temporary bank error"
			if errCode == "RATE_LIMIT_EXCEEDED" {
				msg = "rate limit exceeded"
			} else {
				msg = "institution is unavailable"
			}
			return s.Store.UpdatePlaidItemStatus(ctx, item.ID, domain.PlaidItemActive, msg)
		default:
			return nil
		}
	case "PENDING_DISCONNECT":
		if err := s.Store.SetPlaidConsentExpiration(ctx, item.ID, stringPtr(payload.ConsentExpirationTime)); err != nil {
			return err
		}
		return s.Store.UpdatePlaidItemStatus(ctx, item.ID, domain.PlaidItemActive, "consent expires soon")
	case "LOGIN_REPAIRED":
		if err := s.Store.UpdatePlaidItemStatus(ctx, item.ID, domain.PlaidItemActive, ""); err != nil {
			return err
		}
		_, err := s.QueueSync(ctx, item.ID, false)
		return err
	case "NEW_ACCOUNTS_AVAILABLE":
		if err := s.Store.SetPlaidAccountsCheck(ctx, item.ID, nil); err != nil {
			return err
		}
		_, err := s.QueueSync(ctx, item.ID, false)
		return err
	case "USER_PERMISSION_REVOKED":
		if err := s.Store.RevokePlaidItem(ctx, item.ID); err != nil {
			return err
		}
		return s.Store.DeletePlaidAccounts(ctx, item.ID)
	case "USER_ACCOUNT_REVOKED":
		if strings.TrimSpace(payload.AccountID) == "" {
			return nil
		}
		return s.Store.DeletePlaidAccountMapping(ctx, item.ID, payload.AccountID)
	case "WEBHOOK_UPDATE_ACKNOWLEDGED", "PENDING_EXPIRATION":
		return nil
	default:
		return nil
	}
}

// ItemUser returns the owner of an Item.
func (s *Service) ItemUser(ctx context.Context, itemID int64) (int64, error) {
	if !s.Available() {
		return 0, errNotConfigured("plaid is not available")
	}
	item, err := s.Store.GetPlaidItem(ctx, itemID)
	if err != nil {
		return 0, err
	}
	return item.UserID, nil
}

// QueueSync queues a sync job for an Item.
func (s *Service) QueueSync(ctx context.Context, itemID int64, expedite bool) (domain.PlaidSyncJob, error) {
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
func (s *Service) DecryptItemToken(item domain.PlaidItem) (string, error) {
	if !s.Available() {
		return "", errNotConfigured("plaid is not available")
	}
	if len(item.AccessTokenEnc) == 0 {
		return "", fmt.Errorf("access token is missing")
	}
	return DecryptAccessToken(s.Config.PlaidTokenKey, item.AccessTokenEnc)
}

// SyncItem syncs one Item and returns the counts.
func (s *Service) SyncItem(ctx context.Context, itemID int64) (added, modified, removed, skipped int, err error) {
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
		_ = s.Store.UpdatePlaidItemStatus(ctx, itemID, domain.PlaidItemError, "the access token cannot be read")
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
			s.logSync(item, added, modified, removed, skipped, time.Since(start), "stopped: item not active")
			return added, modified, removed, skipped, noRetry(fmt.Errorf("item is not active"))
		}

		page, err := s.Client.SyncTransactions(ctx, token, cursor, syncPageCount, true)
		if err != nil {
			return added, modified, removed, skipped, s.handleSyncError(ctx, itemID, cursor, err)
		}

		if page.HasMore && current.SyncLoopCursor == nil {
			loop := cursor
			if err := s.Store.SetPlaidSyncLoopCursor(ctx, itemID, &loop); err != nil {
				return added, modified, removed, skipped, retryable(err)
			}
		}

		addedRows, modRows, remRows, err := convertSyncPage(page, accountCurrency)
		if err != nil {
			_ = s.Store.UpdatePlaidItemStatus(ctx, itemID, domain.PlaidItemError, "could not parse a Plaid amount")
			return added, modified, removed, skipped, noRetry(err)
		}
		a, m, r, sk, err := s.Store.ApplyPlaidPage(ctx, itemID, addedRows, modRows, remRows, page.NextCursor, page.HasMore)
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

	if shouldRefreshItem(item.LastCheckedAt) {
		resp, err := s.Client.GetItem(ctx, token)
		if err != nil {
			s.logf("plaid item check failed: item=%d err=%v", itemID, err)
		} else {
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

func convertSyncPage(page SyncResponse, accountCurrency map[string]string) ([]domain.PlaidTransaction, []domain.PlaidTransaction, []domain.PlaidRemoved, error) {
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

func convertSyncTx(tx SyncTransaction, accountCurrency map[string]string) (domain.PlaidTransaction, error) {
	amount, err := ParsePlaidAmount(tx.Amount)
	if err != nil {
		return domain.PlaidTransaction{}, fmt.Errorf("transaction %s: %w", tx.TransactionID, err)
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

func (s *Service) handleSyncError(ctx context.Context, itemID int64, cursor string, err error) error {
	var pe *PlaidError
	if errors.As(err, &pe) {
		code := strings.ToUpper(pe.ErrorCode)
		switch code {
		case "ITEM_LOGIN_REQUIRED":
			_ = s.Store.UpdatePlaidItemStatus(ctx, itemID, domain.PlaidItemLoginRequired, "bank login needs repair")
			return noRetry(fmt.Errorf("%s", code))
		case "ITEM_NOT_FOUND", "USER_PERMISSION_REVOKED", "ACCESS_NOT_GRANTED", "INVALID_ACCESS_TOKEN":
			_ = s.Store.RevokePlaidItem(ctx, itemID)
			_ = s.Store.DeletePlaidAccounts(ctx, itemID)
			return noRetry(fmt.Errorf("%s", code))
		case "TRANSACTIONS_SYNC_MUTATION_DURING_PAGINATION":
			return retryable(fmt.Errorf("%s", code))
		case "PRODUCT_NOT_READY", "INSTITUTION_DOWN", "RATE_LIMIT_EXCEEDED":
			_ = s.Store.UpdatePlaidItemStatus(ctx, itemID, domain.PlaidItemActive, displayPlaidError(err, "temporary sync error"))
			return retryable(fmt.Errorf("%s", code))
		}
		// Other Plaid errors: treat as temporary unless parse/config-like? keep active and retry.
		_ = s.Store.UpdatePlaidItemStatus(ctx, itemID, domain.PlaidItemActive, displayPlaidError(err, "sync failed"))
		return retryable(err)
	}
	// Non-Plaid errors (network, parse, etc.).
	_ = s.Store.UpdatePlaidItemStatus(ctx, itemID, domain.PlaidItemActive, "temporary sync error")
	_ = cursor
	return retryable(err)
}

func (s *Service) logSync(item domain.PlaidItem, added, modified, removed, skipped int, dur time.Duration, result string) {
	if s.logf == nil {
		return
	}
	s.logf("plaid sync item=%d institution=%q added=%d modified=%d removed=%d skipped=%d duration=%s result=%s",
		item.ID, item.InstitutionName, added, modified, removed, skipped, dur, result)
}

func displayPlaidError(err error, fallback string) string {
	if err == nil {
		return fallback
	}
	var pe *PlaidError
	if errors.As(err, &pe) {
		if pe.DisplayMessage != "" {
			return pe.DisplayMessage
		}
		if pe.ErrorMessage != "" {
			return pe.ErrorMessage
		}
		if pe.ErrorCode != "" {
			return pe.ErrorCode
		}
	}
	if fallback != "" {
		return fallback
	}
	return err.Error()
}

func stringPtr(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}
