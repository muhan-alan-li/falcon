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

// clientUserID returns the Plaid user ID for a local user.
func clientUserID(userID int64) string {
	return fmt.Sprintf("budget-user-%d", userID)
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
	resp, err := s.Client.CreateLinkToken(
		ctx,
		LinkTokenRequest{ClientUserID: clientUserID(userID)},
	)
	if err != nil {
		return LinkTokenResponse{}, errExchangeFailed(
			mapPlaidCallError(err, "could not create a link token").Error(),
		)
	}
	return resp, nil
}

// Exchange exchanges a public token and stores the Item and candidate accounts.
func (s *Service) Exchange(
	ctx context.Context,
	userID int64,
	publicToken string,
) (domain.PlaidItem, []domain.PlaidAccount, error) {
	if !s.Available() {
		return domain.PlaidItem{}, nil, errNotConfigured("plaid is not available")
	}
	ex, err := s.Client.ExchangePublicToken(ctx, publicToken)
	if err != nil {
		return domain.PlaidItem{}, nil, errExchangeFailed(
			displayPlaidError(err, "could not exchange the public token"),
		)
	}
	n, err := s.Store.CountPlaidItemsByUser(ctx, userID)
	if err != nil {
		return domain.PlaidItem{}, nil, err
	}
	if n >= s.maxItems() {
		if rmErr := s.Client.RemoveItem(ctx, ex.AccessToken); rmErr != nil &&
			s.logf != nil {
			s.logf("plaid item limit cleanup failed: %v", rmErr)
		}
		return domain.PlaidItem{}, nil, errItemLimit(s.maxItems())
	}
	itemResp, err := s.Client.GetItem(ctx, ex.AccessToken)
	if err != nil {
		return domain.PlaidItem{}, nil, errExchangeFailed(
			displayPlaidError(err, "could not read the item"),
		)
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
		return domain.PlaidItem{}, nil, errExchangeFailed(
			displayPlaidError(err, "could not read the accounts"),
		)
	}
	enc, err := EncryptAccessToken(s.Config.PlaidTokenKey, ex.AccessToken)
	if err != nil {
		return domain.PlaidItem{}, nil, errNotConfigured(
			"could not protect the access token",
		)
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
		item, err := s.Store.GetPlaidItem(ctx, view.ID)
		if err != nil {
			continue
		}
		if !shouldRefreshItem(item.LastItemCheckAt) {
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
		s.applyItemError(ctx, item, resp.Item.Error)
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

// setItemStatus stores a status and logs a transition. The log is the only
// history of when a bank session ended.
func (s *Service) setItemStatus(
	ctx context.Context,
	itemID int64,
	status domain.PlaidItemStatus,
	reason string,
) error {
	if s.logf != nil {
		if item, err := s.Store.GetPlaidItem(ctx, itemID); err == nil &&
			item.Status != status {
			s.logf(
				"plaid item status: item=%d from=%s to=%s reason=%q",
				itemID,
				item.Status,
				status,
				reason,
			)
		}
	}
	return s.Store.UpdatePlaidItemStatus(ctx, itemID, status, reason)
}

// applyItemError records the Item error that /item/get reports. A lost webhook
// leaves the local status stale, so the read path is the fallback.
func (s *Service) applyItemError(
	ctx context.Context,
	item domain.PlaidItem,
	pe *PlaidError,
) {
	if pe == nil {
		if item.Status == domain.PlaidItemLoginRequired ||
			item.Status == domain.PlaidItemError {
			if err := s.setItemStatus(ctx, item.ID, domain.PlaidItemActive, ""); err != nil {
				return
			}
			_, _ = s.QueueSync(ctx, item.ID, false)
		}
		return
	}
	switch strings.ToUpper(pe.ErrorCode) {
	case "ITEM_LOGIN_REQUIRED":
		_ = s.setItemStatus(
			ctx,
			item.ID,
			domain.PlaidItemLoginRequired,
			"bank login needs repair",
		)
	case "ITEM_NOT_FOUND",
		"USER_PERMISSION_REVOKED",
		"ACCESS_NOT_GRANTED",
		"INVALID_ACCESS_TOKEN":
		if err := s.Store.RevokePlaidItem(ctx, item.ID); err == nil {
			_ = s.Store.DeletePlaidAccounts(ctx, item.ID)
		}
	}
}

// MapAccounts creates app accounts for the selected Plaid accounts and queues a sync.
func (s *Service) MapAccounts(
	ctx context.Context,
	itemID int64,
	mappings []domain.PlaidMapping,
) ([]domain.Account, domain.PlaidSyncJob, error) {
	if !s.Available() {
		return nil, domain.PlaidSyncJob{}, errNotConfigured("plaid is not available")
	}
	if len(mappings) == 0 {
		return nil, domain.PlaidSyncJob{}, domain.Invalid(
			"accounts",
			"select at least one account",
		)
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
			return nil, domain.PlaidSyncJob{}, domain.Invalid(
				"plaid_account_id",
				"the account does not belong to the item",
			)
		}
		if pa.AccountID != nil {
			return nil, domain.PlaidSyncJob{}, apiErr(
				ErrCodeAccountExists,
				http.StatusConflict,
				"the Plaid account is already mapped",
			)
		}
		if !pa.Supported {
			if strings.EqualFold(pa.Type, "investment") {
				return nil, domain.PlaidSyncJob{}, apiErr(
					ErrCodeInvestmentUnsupported,
					http.StatusBadRequest,
					"Wealthsimple Invest and Trade are not supported yet. Use CSV import for this account.",
				)
			}
			if strings.TrimSpace(pa.Currency) == "" ||
				!strings.EqualFold(pa.Currency, "CAD") {
				return nil, domain.PlaidSyncJob{}, apiErr(
					ErrCodeCurrencyUnsupported,
					http.StatusBadRequest,
					"the account currency must be CAD",
				)
			}
			return nil, domain.PlaidSyncJob{}, apiErr(
				ErrCodeAccountTypeUnsupported,
				http.StatusBadRequest,
				"the account type is not supported",
			)
		}
		if strings.TrimSpace(pa.Currency) != "CAD" {
			return nil, domain.PlaidSyncJob{}, apiErr(
				ErrCodeCurrencyUnsupported,
				http.StatusBadRequest,
				"the account currency must be CAD",
			)
		}
		imp := strings.TrimSpace(m.ImportFrom)
		if err := domain.ValidateDate(imp, "import_from"); err != nil {
			return nil, domain.PlaidSyncJob{}, err
		}
		if imp > today {
			return nil, domain.PlaidSyncJob{}, domain.Invalid(
				"import_from",
				"import_from must not be after today",
			)
		}
		if imp < minImport {
			return nil, domain.PlaidSyncJob{}, domain.Invalid(
				"import_from",
				"import_from must not be more than 90 days before the link date",
			)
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
			return nil, domain.PlaidSyncJob{}, domain.Invalid(
				"name",
				"name is required",
			)
		}
		if len(name) > domain.MaxAccountName {
			return nil, domain.PlaidSyncJob{}, domain.Invalid(
				"name",
				fmt.Sprintf(
					"name must be at most %d characters",
					domain.MaxAccountName,
				),
			)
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
	resp, err := s.Client.CreateUpdateLinkToken(ctx, token, clientUserID(item.UserID))
	if err != nil {
		return LinkTokenResponse{}, errUpdateFailed(
			displayPlaidError(err, "could not create an update link token"),
		)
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
		if item.Status == domain.PlaidItemActive {
			// A LOGIN_REPAIRED webhook can arrive before the client completes.
			// A repeat completion is a success, not a conflict.
			return s.QueueSync(ctx, itemID, true)
		}
		return domain.PlaidSyncJob{}, errUpdateFailed("")
	}
	if err := s.setItemStatus(ctx, itemID, domain.PlaidItemActive, ""); err != nil {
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
				return errRemoveFailed(
					displayPlaidError(
						err,
						"could not remove the item at Plaid",
					),
				)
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
func (s *Service) ResolveTransaction(
	ctx context.Context,
	transactionID, amountMinor int64,
	fxRate string,
) (domain.Transaction, error) {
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
func (s *Service) DecryptItemToken(item domain.PlaidItem) (string, error) {
	if !s.Available() {
		return "", errNotConfigured("plaid is not available")
	}
	if len(item.AccessTokenEnc) == 0 {
		return "", fmt.Errorf("access token is missing")
	}
	return DecryptAccessToken(s.Config.PlaidTokenKey, item.AccessTokenEnc)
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
