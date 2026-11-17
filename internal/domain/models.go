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
	SpaceID   int64       `json:"space_id"`
	Name      string      `json:"name"`
	Type      AccountType `json:"type"`
	Currency  string      `json:"currency"`
	Format    string      `json:"format"`
	CreatedAt time.Time   `json:"created_at"`
}

type Import struct {
	ID          int64     `json:"id"`
	AccountID   int64     `json:"account_id"`
	AccountName string    `json:"account_name,omitempty"`
	FileName    string    `json:"file_name"`
	StoredPath  string    `json:"stored_path"`
	SHA256      string    `json:"sha256"`
	Format      string    `json:"format"`
	PeriodStart *string   `json:"period_start"`
	PeriodEnd   *string   `json:"period_end"`
	RowCount    int       `json:"row_count"`
	ImportedAt  time.Time `json:"imported_at"`
}

type Label struct {
	ID        int64     `json:"id"`
	SpaceID   int64     `json:"space_id"`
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
// A zero SpaceID does not filter by space.
type TransactionFilter struct {
	SpaceID        int64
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
	AccountID         *int64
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

type Budget struct {
	LabelID     int64     `json:"label_id"`
	LabelName   string    `json:"label_name,omitempty"`
	AmountMinor int64     `json:"amount_minor"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type CategorySpend struct {
	LabelID            *int64 `json:"label_id"`
	LabelName          string `json:"label_name"`
	SpendMinor         int64  `json:"spend_minor"`
	TransactionCount   int    `json:"transaction_count"`
	MonthlyBudgetMinor *int64 `json:"monthly_budget_minor"`
	RemainingMinor     *int64 `json:"remaining_minor"`
	OverBudget         bool   `json:"over_budget"`
	OverBudgetByMinor  int64  `json:"over_budget_by_minor"`
	SharePct           int    `json:"share_pct"`
}

type MerchantSpend struct {
	Payee            string `json:"payee"`
	SpendMinor       int64  `json:"spend_minor"`
	TransactionCount int    `json:"transaction_count"`
}

type Dashboard struct {
	Month                string          `json:"month"`
	Days                 int             `json:"days"`
	MoneyIn              int64           `json:"money_in"`
	MoneyOut             int64           `json:"money_out"`
	Net                  int64           `json:"net"`
	TransactionCount     int             `json:"transaction_count"`
	ExpenseCount         int             `json:"expense_count"`
	AverageDaily         int64           `json:"average_daily"`
	LargestExpense       int64           `json:"largest_expense"`
	Categories           []CategorySpend `json:"categories"`
	Merchants            []MerchantSpend `json:"merchants"`
	Recent               []Transaction   `json:"recent"`
	TotalBudgetMinor     int64           `json:"total_budget_minor"`
	BudgetCount          int             `json:"budget_count"`
	BudgetedSpendMinor   int64           `json:"budgeted_spend_minor"`
	UnbudgetedSpendMinor int64           `json:"unbudgeted_spend_minor"`
	BudgetPct            int             `json:"budget_pct"`
	OverBudgetCount      int             `json:"over_budget_count"`
	OverBudgetMinor      int64           `json:"over_budget_minor"`
}

// SpaceKind is the sharing scope of a space.
type SpaceKind string

const (
	SpacePersonal SpaceKind = "personal"
	SpaceShared   SpaceKind = "shared"
)

// User is one person who signs in.
type User struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
}

// Space holds accounts, labels, and budgets. A user is a member of each
// space that the user can access.
type Space struct {
	ID   int64     `json:"id"`
	Kind SpaceKind `json:"kind"`
	Name string    `json:"name"`
}

// Session is the identity of one request and the spaces of that user.
type Session struct {
	User   User    `json:"user"`
	Spaces []Space `json:"spaces"`
}
