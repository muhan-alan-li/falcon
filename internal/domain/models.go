package domain

import "time"

// AccountType is the kind of account.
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

// Account is one bank account of a user.
type Account struct {
	ID          int64       `json:"id"`
	UserID      int64       `json:"user_id"`
	Name        string      `json:"name"`
	Type        AccountType `json:"type"`
	Currency    string      `json:"currency"`
	Format      string      `json:"format"`
	PlaidLinked bool        `json:"plaid_linked"`
	CreatedAt   time.Time   `json:"created_at"`
}

// Import is one stored statement file.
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

// LabelKind is the money direction of a label.
type LabelKind string

const (
	LabelKindOut LabelKind = "out"
	LabelKindIn  LabelKind = "in"
)

func (k LabelKind) Valid() bool {
	switch k {
	case LabelKindOut, LabelKindIn:
		return true
	}
	return false
}

// Label is one category of a user. A label belongs to one money direction.
type Label struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Name      string    `json:"name"`
	Kind      LabelKind `json:"kind"`
	CreatedAt time.Time `json:"created_at"`
}

// LabelWithCount is a label and the number of its transactions.
type LabelWithCount struct {
	Label
	TransactionCount int `json:"transaction_count"`
}

// Transaction is one bank transaction.
type Transaction struct {
	ID                  int64      `json:"id"`
	AccountID           int64      `json:"account_id"`
	AccountName         string     `json:"account_name,omitempty"`
	ExternalID          *string    `json:"external_id"`
	PostedOn            string     `json:"posted_on"`
	TransactedOn        *string    `json:"transacted_on"`
	AmountMinor         int64      `json:"amount_minor"`
	Currency            string     `json:"currency"`
	Payee               string     `json:"payee"`
	Memo                string     `json:"memo"`
	LabelID             *int64     `json:"label_id"`
	LabelName           *string    `json:"label_name"`
	Excluded            bool       `json:"excluded"`
	DeletedAt           *time.Time `json:"deleted_at"`
	DeletedBy           string     `json:"deleted_by"`
	Source              string     `json:"source"`
	SourceImportID      *int64     `json:"source_import_id"`
	SourceFileName      *string    `json:"source_file_name"`
	Pending             bool       `json:"pending"`
	Reviewed            bool       `json:"reviewed"`
	OriginalAmountMinor *int64     `json:"original_amount_minor"`
	OriginalCurrency    string     `json:"original_currency"`
	FxRate              string     `json:"fx_rate"`
	NeedsReview         bool       `json:"needs_review"`
	ReviewReason        string     `json:"review_reason"`
	UserEditedFields    string     `json:"-"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

// TransactionFilter selects transactions. A zero Limit means all rows.
// A zero UserID does not filter by user.
type TransactionFilter struct {
	UserID         int64
	AccountID      *int64
	LabelID        *int64
	Direction      LabelKind
	Unlabeled      bool
	From           string
	To             string
	Query          string
	Excluded       *bool
	Pending        *bool
	NeedsReview    *bool
	Reviewed       *bool
	IncludeDeleted bool
	Limit          int
	Offset         int
	Sort           string
}

// TransactionPage is one page of a transaction query.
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
	Reviewed          *bool
}

// Budget is one monthly amount for a label.
type Budget struct {
	LabelID     int64     `json:"label_id"`
	LabelName   string    `json:"label_name,omitempty"`
	AmountMinor int64     `json:"amount_minor"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// CategorySpend is the spend of one label in a month.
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

// CategoryIncome is the money in of one label in a month.
type CategoryIncome struct {
	LabelID          *int64 `json:"label_id"`
	LabelName        string `json:"label_name"`
	IncomeMinor      int64  `json:"income_minor"`
	TransactionCount int    `json:"transaction_count"`
	SharePct         int    `json:"share_pct"`
}

// MerchantSpend is the spend of one payee in a month.
type MerchantSpend struct {
	Payee            string `json:"payee"`
	SpendMinor       int64  `json:"spend_minor"`
	TransactionCount int    `json:"transaction_count"`
}

// Dashboard holds the totals of one month.
type Dashboard struct {
	Month                string           `json:"month"`
	Days                 int              `json:"days"`
	MoneyIn              int64            `json:"money_in"`
	MoneyOut             int64            `json:"money_out"`
	Net                  int64            `json:"net"`
	TransactionCount     int              `json:"transaction_count"`
	ExpenseCount         int              `json:"expense_count"`
	AverageDaily         int64            `json:"average_daily"`
	LargestExpense       int64            `json:"largest_expense"`
	NeedsReviewCount     int              `json:"needs_review_count"`
	IncludesPending      bool             `json:"includes_pending"`
	Categories           []CategorySpend  `json:"categories"`
	IncomeCategories     []CategoryIncome `json:"income_categories"`
	Merchants            []MerchantSpend  `json:"merchants"`
	Recent               []Transaction    `json:"recent"`
	TotalBudgetMinor     int64            `json:"total_budget_minor"`
	BudgetCount          int              `json:"budget_count"`
	BudgetedSpendMinor   int64            `json:"budgeted_spend_minor"`
	UnbudgetedSpendMinor int64            `json:"unbudgeted_spend_minor"`
	BudgetPct            int              `json:"budget_pct"`
	OverBudgetCount      int              `json:"over_budget_count"`
	OverBudgetMinor      int64            `json:"over_budget_minor"`
}

// User is one person who signs in.
type User struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
}

// Session is the identity of one request and every user that the request can view.
type Session struct {
	User               User   `json:"user"`
	Users              []User `json:"users"`
	PlaidEnabled       bool   `json:"plaid_enabled"`
	ConnectionsEnabled bool   `json:"connections_enabled"`
	ClassifyEnabled    bool   `json:"classify_enabled"`
}
