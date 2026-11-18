package plaid

import (
	"encoding/json"
	"time"
)

// LinkTokenUser identifies the user in a link token request.
type LinkTokenUser struct {
	ClientUserID string `json:"client_user_id"`
}

// LinkTokenRequest is a request to create a link token.
type LinkTokenRequest struct {
	ClientUserID string                 `json:"-"`
	ClientName   string                 `json:"client_name,omitempty"`
	Products     []string               `json:"products,omitempty"`
	CountryCodes []string               `json:"country_codes,omitempty"`
	Language     string                 `json:"language,omitempty"`
	User         *LinkTokenUser         `json:"user,omitempty"`
	Webhook      string                 `json:"webhook,omitempty"`
	RedirectURI  string                 `json:"redirect_uri,omitempty"`
	Transactions *LinkTokenTransactions `json:"transactions,omitempty"`
}

// LinkTokenTransactions holds transaction options for a link token request.
type LinkTokenTransactions struct {
	DaysRequested int `json:"days_requested,omitempty"`
}

// LinkTokenResponse is the response from /link/token/create.
type LinkTokenResponse struct {
	LinkToken  string    `json:"link_token"`
	Expiration time.Time `json:"expiration"`
	RequestID  string    `json:"request_id"`
}

// ExchangeResponse is the response from /item/public_token/exchange.
type ExchangeResponse struct {
	AccessToken string `json:"access_token"`
	ItemID      string `json:"item_id"`
	RequestID   string `json:"request_id"`
}

// ItemStatusTransactions holds transaction status for an Item.
type ItemStatusTransactions struct {
	LastSuccessfulUpdate *time.Time `json:"last_successful_update"`
	LastFailedUpdate     *time.Time `json:"last_failed_update"`
}

// ItemStatus holds status information for an Item.
type ItemStatus struct {
	Transactions *ItemStatusTransactions `json:"transactions"`
}

// Item is the Plaid Item object.
type Item struct {
	ItemID        string      `json:"item_id"`
	InstitutionID string      `json:"institution_id"`
	Webhook       string      `json:"webhook"`
	Error         *PlaidError `json:"error"`
}

// ItemResponse is the response from /item/get.
type ItemResponse struct {
	Item      Item        `json:"item"`
	Status    *ItemStatus `json:"status"`
	RequestID string      `json:"request_id"`
}

// Institution is a Plaid institution.
type Institution struct {
	InstitutionID string   `json:"institution_id"`
	Name          string   `json:"name"`
	Products      []string `json:"products"`
	CountryCodes  []string `json:"country_codes"`
	OAuth         bool     `json:"oauth"`
}

// BankAccount is a Plaid account from /accounts/get.
type BankAccount struct {
	AccountID    string          `json:"account_id"`
	Name         string          `json:"name"`
	OfficialName string          `json:"official_name"`
	Mask         string          `json:"mask"`
	Type         string          `json:"type"`
	Subtype      string          `json:"subtype"`
	Balances     AccountBalances `json:"balances"`
}

// AccountBalances holds balance and currency fields for an account.
type AccountBalances struct {
	ISOCurrencyCode        string `json:"iso_currency_code"`
	UnofficialCurrencyCode string `json:"unofficial_currency_code"`
}

// AccountsResponse is the response from /accounts/get.
type AccountsResponse struct {
	Accounts  []BankAccount `json:"accounts"`
	RequestID string        `json:"request_id"`
}

// SyncTransaction is one transaction from /transactions/sync.
type SyncTransaction struct {
	TransactionID          string      `json:"transaction_id"`
	AccountID              string      `json:"account_id"`
	Amount                 json.Number `json:"amount"`
	ISOCurrencyCode        string      `json:"iso_currency_code"`
	UnofficialCurrencyCode string      `json:"unofficial_currency_code"`
	Date                   string      `json:"date"`
	AuthorizedDate         *string     `json:"authorized_date"`
	Name                   string      `json:"name"`
	MerchantName           string      `json:"merchant_name"`
	OriginalDescription    string      `json:"original_description"`
	Pending                bool        `json:"pending"`
	PendingTransactionID   *string     `json:"pending_transaction_id"`
}

// SyncResponse is the response from /transactions/sync.
type SyncResponse struct {
	Added      []SyncTransaction    `json:"added"`
	Modified   []SyncTransaction    `json:"modified"`
	Removed    []RemovedTransaction `json:"removed"`
	NextCursor string               `json:"next_cursor"`
	HasMore    bool                 `json:"has_more"`
	RequestID  string               `json:"request_id"`
}

// SyncPage is one page of sync results.
type SyncPage = SyncResponse

// RemovedTransaction is one removed transaction from /transactions/sync.
type RemovedTransaction struct {
	TransactionID string `json:"transaction_id"`
	AccountID     string `json:"account_id"`
}

// PlaidError is an error response from the Plaid API.
type PlaidError struct {
	ErrorType      string `json:"error_type"`
	ErrorCode      string `json:"error_code"`
	ErrorMessage   string `json:"error_message"`
	DisplayMessage string `json:"display_message"`
	RequestID      string `json:"request_id"`
}

func (e *PlaidError) Error() string {
	if e == nil {
		return "plaid error"
	}
	if e.ErrorCode != "" {
		if e.ErrorMessage != "" {
			return e.ErrorCode + ": " + e.ErrorMessage
		}
		return e.ErrorCode
	}
	if e.ErrorMessage != "" {
		return e.ErrorMessage
	}
	return "plaid error"
}

// Webhook is the parsed Plaid webhook payload.
type Webhook struct {
	WebhookType              string      `json:"webhook_type"`
	WebhookCode              string      `json:"webhook_code"`
	ItemID                   string      `json:"item_id"`
	Error                    *PlaidError `json:"error"`
	InitialUpdateComplete    bool        `json:"initial_update_complete"`
	HistoricalUpdateComplete bool        `json:"historical_update_complete"`
	Environment              string      `json:"environment"`
	NewAccounts              int         `json:"new_accounts"`
	ConsentExpirationTime    string      `json:"consent_expiration_time"`
	AccountID                string      `json:"account_id"`
}
