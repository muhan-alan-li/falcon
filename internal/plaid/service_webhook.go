package plaid

import (
	"context"
	"errors"
	"strings"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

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

func (s *Service) handleTransactionsWebhook(
	ctx context.Context,
	item domain.PlaidItem,
	payload Webhook,
) error {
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

func (s *Service) handleItemWebhook(
	ctx context.Context,
	item domain.PlaidItem,
	payload Webhook,
) error {
	code := strings.ToUpper(payload.WebhookCode)
	switch code {
	case "ERROR":
		errCode := ""
		if payload.Error != nil {
			errCode = strings.ToUpper(payload.Error.ErrorCode)
		}
		switch errCode {
		case "ITEM_LOGIN_REQUIRED":
			return s.Store.UpdatePlaidItemStatus(
				ctx,
				item.ID,
				domain.PlaidItemLoginRequired,
				"bank login needs repair",
			)
		case "ITEM_NOT_FOUND",
			"USER_PERMISSION_REVOKED",
			"ACCESS_NOT_GRANTED",
			"INVALID_ACCESS_TOKEN":
			if err := s.Store.RevokePlaidItem(ctx, item.ID); err != nil {
				return err
			}
			return s.Store.DeletePlaidAccounts(ctx, item.ID)
		case "PENDING_DISCONNECT":
			if err := s.Store.SetPlaidConsentExpiration(ctx, item.ID, stringPtr(payload.ConsentExpirationTime)); err != nil {
				return err
			}
			return s.Store.UpdatePlaidItemStatus(
				ctx,
				item.ID,
				domain.PlaidItemActive,
				"consent expires soon",
			)
		case "INSTITUTION_DOWN", "RATE_LIMIT_EXCEEDED":
			msg := "temporary bank error"
			if errCode == "RATE_LIMIT_EXCEEDED" {
				msg = "rate limit exceeded"
			} else {
				msg = "institution is unavailable"
			}
			return s.Store.UpdatePlaidItemStatus(
				ctx,
				item.ID,
				domain.PlaidItemActive,
				msg,
			)
		default:
			return nil
		}
	case "PENDING_DISCONNECT":
		if err := s.Store.SetPlaidConsentExpiration(ctx, item.ID, stringPtr(payload.ConsentExpirationTime)); err != nil {
			return err
		}
		return s.Store.UpdatePlaidItemStatus(
			ctx,
			item.ID,
			domain.PlaidItemActive,
			"consent expires soon",
		)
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
