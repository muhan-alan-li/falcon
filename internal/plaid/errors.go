package plaid

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/muhan-alan-li/falcon/internal/domain"
)

// API error codes from the Plaid design.
const (
	ErrCodeDisabled               = "plaid_disabled"
	ErrCodeNotConfigured          = "plaid_not_configured"
	ErrCodeInvalidLinkToken       = "plaid_invalid_link_token"
	ErrCodeExchangeFailed         = "plaid_exchange_failed"
	ErrCodeInvestmentUnsupported  = "plaid_investment_unsupported"
	ErrCodeItemLoginRequired      = "plaid_item_login_required"
	ErrCodeAccountExists          = "plaid_account_exists"
	ErrCodeAccountLinked          = "plaid_account_linked"
	ErrCodeCurrencyUnsupported    = "plaid_currency_unsupported"
	ErrCodeAccountTypeUnsupported = "plaid_account_type_unsupported"
	ErrCodeNameTaken              = "plaid_name_taken"
	ErrCodeWebhookInvalid         = "plaid_webhook_invalid"
	ErrCodeRemoveFailed           = "plaid_remove_failed"
	ErrCodeUpdateFailed           = "plaid_update_failed"
	ErrCodeReviewRequired         = "plaid_review_required"
	ErrCodeItemLimit              = "plaid_item_limit"
)

// APIError is an API-visible Plaid error.
type APIError struct {
	Code    string
	Status  int
	Message string
}

func (e *APIError) Error() string {
	if e == nil {
		return "plaid error"
	}
	if e.Message != "" {
		return e.Code + ": " + e.Message
	}
	return e.Code
}

func apiErr(code string, status int, message string) *APIError {
	return &APIError{Code: code, Status: status, Message: message}
}

func errDisabled(message string) error {
	if message == "" {
		message = "plaid is disabled"
	}
	return apiErr(ErrCodeDisabled, http.StatusServiceUnavailable, message)
}

func errNotConfigured(message string) error {
	if message == "" {
		message = "plaid is not configured"
	}
	return apiErr(ErrCodeNotConfigured, http.StatusServiceUnavailable, message)
}

func errExchangeFailed(message string) error {
	if message == "" {
		message = "could not exchange the public token"
	}
	return apiErr(ErrCodeExchangeFailed, http.StatusBadGateway, message)
}

func errItemLimit(max int) error {
	return apiErr(ErrCodeItemLimit, http.StatusConflict,
		fmt.Sprintf("this user has reached the Plaid bank connection limit (%d)", max))
}

func errRemoveFailed(message string) error {
	if message == "" {
		message = "could not remove the item at Plaid"
	}
	return apiErr(ErrCodeRemoveFailed, http.StatusBadGateway, message)
}

func errUpdateFailed(message string) error {
	if message == "" {
		message = "the item does not need a reconnect"
	}
	return apiErr(ErrCodeUpdateFailed, http.StatusConflict, message)
}

func errReviewRequired(message string) error {
	if message == "" {
		message = "the transaction needs a CAD amount"
	}
	return apiErr(ErrCodeReviewRequired, http.StatusConflict, message)
}

// syncRetryable marks an error that the sync worker should retry.
type syncRetryable struct {
	err error
}

func (e syncRetryable) Error() string {
	if e.err == nil {
		return "retryable sync error"
	}
	return e.err.Error()
}

func (e syncRetryable) Unwrap() error { return e.err }

func retryable(err error) error {
	if err == nil {
		return nil
	}
	return syncRetryable{err: err}
}

// IsRetryableSyncError reports whether a sync error should be retried.
func IsRetryableSyncError(err error) bool {
	var r syncRetryable
	return errors.As(err, &r)
}

// syncNoRetry marks a sync failure that must not be retried by the worker.
type syncNoRetry struct {
	err error
}

func (e syncNoRetry) Error() string {
	if e.err == nil {
		return "sync error"
	}
	return e.err.Error()
}

func (e syncNoRetry) Unwrap() error { return e.err }

func noRetry(err error) error {
	if err == nil {
		return nil
	}
	return syncNoRetry{err: err}
}

// IsNoRetrySyncError reports whether a sync error must not be retried.
func IsNoRetrySyncError(err error) bool {
	var n syncNoRetry
	return errors.As(err, &n)
}

func mapPlaidCallError(err error, fallback string) error {
	if err == nil {
		return nil
	}
	var pe *PlaidError
	if errors.As(err, &pe) {
		msg := pe.DisplayMessage
		if msg == "" {
			msg = pe.ErrorMessage
		}
		if msg == "" {
			msg = fallback
		}
		return fmt.Errorf("%s: %s", pe.ErrorCode, msg)
	}
	return err
}

func mapMappingDBError(err error) error {
	if err == nil {
		return nil
	}
	var ve *domain.ValidationError
	if errors.As(err, &ve) {
		msg := ve.Message
		switch {
		case msg == "investment accounts are not supported":
			return apiErr(
				ErrCodeInvestmentUnsupported,
				http.StatusBadRequest,
				"Wealthsimple Invest and Trade are not supported yet. Use CSV import for this account.",
			)
		case msg == "currency must be CAD":
			return apiErr(
				ErrCodeCurrencyUnsupported,
				http.StatusBadRequest,
				"the account currency must be CAD",
			)
		case msg == "account type is not supported":
			return apiErr(
				ErrCodeAccountTypeUnsupported,
				http.StatusBadRequest,
				"the account type is not supported",
			)
		case ve.Field == "name":
			return ve
		case ve.Field == "import_from":
			return ve
		default:
			return ve
		}
	}
	if errors.Is(err, domain.ErrConflict) {
		s := err.Error()
		if strings.Contains(s, "plaid account already mapped") {
			return apiErr(
				ErrCodeAccountExists,
				http.StatusConflict,
				"the Plaid account is already mapped",
			)
		}
		// A unique account name for the user fails with a conflict.
		return apiErr(
			ErrCodeNameTaken,
			http.StatusConflict,
			"the account name is already used",
		)
	}
	return err
}

// IsAPIError reports whether err is an APIError and returns it.
func IsAPIError(err error) (*APIError, bool) {
	var e *APIError
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}
