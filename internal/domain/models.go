package domain

import "time"

type AccountType string

const (
	AccountChequing   AccountType = "chequing"
	AccountSavings    AccountType = "savings"
	AccountCreditCard AccountType = "credit_card"
)

func (t AccountType) Valid() bool {
	switch t {
	case AccountChequing, AccountSavings, AccountCreditCard:
		return true
	}
	return false
}

type Account struct {
	ID        int64       `json:"id"`
	Name      string      `json:"name"`
	Type      AccountType `json:"type"`
	Currency  string      `json:"currency"`
	CreatedAt time.Time   `json:"created_at"`
}

type Import struct {
	ID          int64     `json:"id"`
	AccountID   int64     `json:"account_id"`
	AccountName string    `json:"account_name,omitempty"`
	FileName    string    `json:"file_name"`
	StoredPath  string    `json:"stored_path"`
	SHA256      string    `json:"sha256"`
	PeriodStart *string   `json:"period_start"`
	PeriodEnd   *string   `json:"period_end"`
	RowCount    int       `json:"row_count"`
	ImportedAt  time.Time `json:"imported_at"`
}

type Label struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type LabelWithCount struct {
	Label
	TransactionCount int `json:"transaction_count"`
}

type Transaction struct {
	ID             int64      `json:"id"`
	AccountID      int64      `json:"account_id"`
	AccountName    string     `json:"account_name,omitempty"`
	ExternalID     *string    `json:"external_id"`
	PostedOn       string     `json:"posted_on"`
	TransactedOn   *string    `json:"transacted_on"`
	AmountMinor    int64      `json:"amount_minor"`
	Currency       string     `json:"currency"`
	Payee          string     `json:"payee"`
	Memo           string     `json:"memo"`
	LabelID        *int64     `json:"label_id"`
	LabelName      *string    `json:"label_name"`
	Excluded       bool       `json:"excluded"`
	DeletedAt      *time.Time `json:"deleted_at"`
	SourceImportID *int64     `json:"source_import_id"`
	SourceFileName *string    `json:"source_file_name"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// TransactionFilter selects transactions. A zero Limit means all rows.
type TransactionFilter struct {
	AccountID      *int64
	LabelID        *int64
	Unlabeled      bool
	From           string
	To             string
	Query          string
	Excluded       *bool
	IncludeDeleted bool
	Limit          int
	Offset         int
	Sort           string
}

type TransactionPage struct {
	Transactions  []Transaction `json:"transactions"`
	TotalCount    int           `json:"total_count"`
	IncludedCount int           `json:"included_count"`
	TotalMinor    int64         `json:"total_minor"`
	Limit         int           `json:"limit"`
	Offset        int           `json:"offset"`
}

// TransactionPatch holds a partial update. A nil field keeps the old value.
type TransactionPatch struct {
	PostedOn          *string
	TransactedOn      *string
	ClearTransactedOn bool
	AmountMinor       *int64
	Payee             *string
	Memo              *string
	LabelID           *int64
	ClearLabel        bool
	Excluded          *bool
}

type SpendRow struct {
	LabelID          *int64 `json:"label_id"`
	LabelName        string `json:"label_name"`
	SpendMinor       int64  `json:"spend_minor"`
	TransactionCount int    `json:"transaction_count"`
}

type SpendReport struct {
	Month           string     `json:"month"`
	Rows            []SpendRow `json:"rows"`
	TotalSpendMinor int64      `json:"total_spend_minor"`
}
