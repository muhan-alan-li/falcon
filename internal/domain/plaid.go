package domain

import "time"

// PlaidItemStatus is the state of one Plaid Item.
type PlaidItemStatus string

const (
	PlaidItemActive        PlaidItemStatus = "active"
	PlaidItemLoginRequired PlaidItemStatus = "login_required"
	PlaidItemError         PlaidItemStatus = "error"
	PlaidItemRevoked       PlaidItemStatus = "revoked"
)

// Valid reports whether the status is a known Item status.
func (s PlaidItemStatus) Valid() bool {
	switch s {
	case PlaidItemActive, PlaidItemLoginRequired, PlaidItemError, PlaidItemRevoked:
		return true
	}
	return false
}

// PlaidJobState is the state of one sync job.
type PlaidJobState string

const (
	PlaidJobQueued  PlaidJobState = "queued"
	PlaidJobRunning PlaidJobState = "running"
	PlaidJobDone    PlaidJobState = "done"
	PlaidJobFailed  PlaidJobState = "failed"
)

// Valid reports whether the state is a known job state.
func (s PlaidJobState) Valid() bool {
	switch s {
	case PlaidJobQueued, PlaidJobRunning, PlaidJobDone, PlaidJobFailed:
		return true
	}
	return false
}

// PlaidItem is one bank login for one user.
type PlaidItem struct {
	ID                       int64           `json:"id"`
	UserID                   int64           `json:"user_id"`
	PlaidItemID              string          `json:"plaid_item_id"`
	InstitutionID            string          `json:"institution_id"`
	InstitutionName          string          `json:"institution_name"`
	AccessTokenEnc           []byte          `json:"-"`
	AccessTokenKeyVersion    int             `json:"-"`
	Cursor                   string          `json:"-"`
	SyncLoopCursor           *string         `json:"-"`
	ResyncRequested          bool            `json:"-"`
	InitialUpdateComplete    bool            `json:"initial_update_complete"`
	HistoricalUpdateComplete bool            `json:"historical_update_complete"`
	Status                   PlaidItemStatus `json:"status"`
	ConsentExpirationTime    *string         `json:"consent_expiration_time,omitempty"`
	LastSyncedAt             *time.Time      `json:"last_synced_at,omitempty"`
	LastCheckedAt            *string         `json:"last_checked_at,omitempty"`
	LastItemCheckAt          *string         `json:"-"`
	LastAccountsCheckAt      *string         `json:"-"`
	LastFailedUpdate         *string         `json:"last_failed_update,omitempty"`
	LastError                string          `json:"last_error"`
	CreatedAt                time.Time       `json:"created_at"`
	UpdatedAt                time.Time       `json:"updated_at"`
}

// PlaidAccount is one candidate or mapped Plaid account.
type PlaidAccount struct {
	PlaidAccountID    string     `json:"plaid_account_id"`
	ItemID            int64      `json:"item_id"`
	AccountID         *int64     `json:"account_id,omitempty"`
	Name              string     `json:"name"`
	OfficialName      string     `json:"official_name"`
	Mask              string     `json:"mask"`
	Type              string     `json:"type"`
	Subtype           string     `json:"subtype"`
	Currency          string     `json:"currency"`
	Supported         bool       `json:"supported"`
	UnsupportedReason string     `json:"unsupported_reason"`
	ImportFrom        *string    `json:"import_from,omitempty"`
	MappedAt          *time.Time `json:"mapped_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

// PlaidSyncJob is one sync job record.
type PlaidSyncJob struct {
	ID            int64         `json:"id"`
	ItemID        int64         `json:"item_id"`
	State         PlaidJobState `json:"state"`
	Attempts      int           `json:"attempts"`
	RunAfter      time.Time     `json:"run_after"`
	StartedAt     *time.Time    `json:"started_at,omitempty"`
	FinishedAt    *time.Time    `json:"finished_at,omitempty"`
	AddedCount    int           `json:"added_count"`
	ModifiedCount int           `json:"modified_count"`
	RemovedCount  int           `json:"removed_count"`
	SkippedCount  int           `json:"skipped_count"`
	LastError     string        `json:"last_error"`
	CreatedAt     time.Time     `json:"created_at"`
}

// PlaidJobSummary is the newest job summary for one Item.
type PlaidJobSummary struct {
	ID            int64         `json:"job_id"`
	State         PlaidJobState `json:"state"`
	AddedCount    int           `json:"added_count"`
	ModifiedCount int           `json:"modified_count"`
	RemovedCount  int           `json:"removed_count"`
	SkippedCount  int           `json:"skipped_count"`
	LastError     string        `json:"last_error"`
	FinishedAt    *time.Time    `json:"finished_at,omitempty"`
}

// PlaidAccountView is one Plaid account in an Item view.
type PlaidAccountView struct {
	PlaidAccountID    string  `json:"plaid_account_id"`
	AccountID         *int64  `json:"account_id,omitempty"`
	Name              string  `json:"name"`
	OfficialName      string  `json:"official_name"`
	Mask              string  `json:"mask"`
	Type              string  `json:"type"`
	Subtype           string  `json:"subtype"`
	Currency          string  `json:"currency"`
	Supported         bool    `json:"supported"`
	UnsupportedReason string  `json:"unsupported_reason"`
	ImportFrom        *string `json:"import_from,omitempty"`
	Mapped            bool    `json:"mapped"`
}

// PlaidItemView is one Item in an API response.
type PlaidItemView struct {
	ID                       int64              `json:"id"`
	InstitutionName          string             `json:"institution_name"`
	Status                   PlaidItemStatus    `json:"status"`
	LastSyncedAt             *time.Time         `json:"last_synced_at,omitempty"`
	LastCheckedAt            *string            `json:"last_checked_at,omitempty"`
	LastFailedUpdate         *string            `json:"last_failed_update,omitempty"`
	InitialUpdateComplete    bool               `json:"initial_update_complete"`
	HistoricalUpdateComplete bool               `json:"historical_update_complete"`
	LastError                string             `json:"last_error"`
	Sync                     *PlaidJobSummary   `json:"sync,omitempty"`
	Accounts                 []PlaidAccountView `json:"accounts"`
}

// PlaidTransaction is one transaction row from a sync response.
type PlaidTransaction struct {
	PlaidTransactionID   string  `json:"plaid_transaction_id"`
	PendingTransactionID *string `json:"pending_transaction_id,omitempty"`
	PlaidAccountID       string  `json:"plaid_account_id"`
	Date                 string  `json:"date"`
	AuthorizedDate       *string `json:"authorized_date,omitempty"`
	// AmountMinor is the transaction amount in minor units. A money-out value is negative.
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
	Pending     bool   `json:"pending"`
	Payee       string `json:"payee"`
	Memo        string `json:"memo"`
}

// PlaidRemoved is one removed transaction from a sync response.
type PlaidRemoved struct {
	PlaidTransactionID string `json:"plaid_transaction_id"`
	PlaidAccountID     string `json:"plaid_account_id"`
}

// PlaidMapping is one account mapping input.
type PlaidMapping struct {
	PlaidAccountID string `json:"plaid_account_id"`
	Name           string `json:"name"`
	ImportFrom     string `json:"import_from"`
}
