package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

func (s *Store) UpsertPlaidCandidates(
	ctx context.Context,
	itemID int64,
	accounts []domain.PlaidAccount,
) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return mapErr(err)
	}
	defer tx.Rollback()
	now := parseNow().Format(timeLayout)
	for _, a := range accounts {
		var existingAccountID sql.NullInt64
		var existingImportFrom, existingMappedAt sql.NullString
		err := tx.QueryRowContext(
			ctx,
			`
			SELECT account_id, import_from, mapped_at FROM plaid_accounts WHERE plaid_account_id = ?`,
			a.PlaidAccountID,
		).Scan(&existingAccountID, &existingImportFrom, &existingMappedAt)
		if err == sql.ErrNoRows {
			_, err = tx.ExecContext(
				ctx,
				`
				INSERT INTO plaid_accounts (
					plaid_account_id, item_id, account_id, name, official_name, mask,
					type, subtype, currency, supported, unsupported_reason,
					import_from, mapped_at, created_at, updated_at
				) VALUES (?, ?, NULL, ?, ?, ?, ?, ?, ?, ?, ?, NULL, NULL, ?, ?)`,
				a.PlaidAccountID,
				itemID,
				a.Name,
				a.OfficialName,
				a.Mask,
				a.Type,
				a.Subtype,
				a.Currency,
				boolInt(a.Supported),
				a.UnsupportedReason,
				now,
				now,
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
		_, err = tx.ExecContext(
			ctx,
			`
			UPDATE plaid_accounts
			SET item_id = ?, name = ?, official_name = ?, mask = ?, type = ?, subtype = ?,
				currency = ?, supported = ?, unsupported_reason = ?, updated_at = ?
			WHERE plaid_account_id = ?`,
			itemID,
			a.Name,
			a.OfficialName,
			a.Mask,
			a.Type,
			a.Subtype,
			a.Currency,
			boolInt(a.Supported),
			a.UnsupportedReason,
			now,
			a.PlaidAccountID,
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

func (s *Store) CreatePlaidMappings(
	ctx context.Context,
	itemID int64,
	mappings []domain.PlaidMapping,
) ([]domain.Account, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, mapErr(err)
	}
	defer tx.Rollback()

	var userID int64
	err = tx.QueryRowContext(ctx, `SELECT user_id FROM plaid_items WHERE id = ?`, itemID).
		Scan(&userID)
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
			return nil, fmt.Errorf(
				"%w: plaid account already mapped",
				domain.ErrConflict,
			)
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
			return nil, domain.Invalid(
				"name",
				fmt.Sprintf(
					"name must be at most %d characters",
					domain.MaxAccountName,
				),
			)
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

	_, err = tx.ExecContext(
		ctx,
		`UPDATE plaid_items SET resync_requested = 1, updated_at = ? WHERE id = ?`,
		nowStr,
		itemID,
	)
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
