export type AccountType = "chequing" | "savings" | "credit_card";

export type SortOption =
  "date_desc" | "date_asc" | "amount_desc" | "amount_asc";

export interface Account {
  id: number;
  user_id: number;
  name: string;
  type: AccountType;
  currency: string;
  format: string;
  plaid_linked: boolean;
  created_at: string;
}

export interface Format {
  id: string;
  label: string;
}

export type LabelKind = "out" | "in";

export interface Label {
  id: number;
  user_id: number;
  name: string;
  kind: LabelKind;
  created_at: string;
}

export interface User {
  id: number;
  name: string;
  email?: string;
}

export interface Session {
  user: User;
  users: User[];
  plaid_enabled: boolean;
  connections_enabled: boolean;
  classify_enabled: boolean;
}

export interface LabelWithCount extends Label {
  transaction_count: number;
}

export type TransactionSource = "manual" | "csv" | "plaid";
export type DeletedBy = "" | "user" | "bank";

export interface Transaction {
  id: number;
  account_id: number;
  account_name: string;
  external_id: string | null;
  posted_on: string;
  transacted_on: string | null;
  amount_minor: number;
  currency: string;
  payee: string;
  memo: string;
  label_id: number | null;
  label_name: string | null;
  excluded: boolean;
  deleted_at: string | null;
  source: TransactionSource;
  pending: boolean;
  reviewed: boolean;
  needs_review: boolean;
  review_reason: string;
  original_amount_minor: number | null;
  original_currency: string;
  fx_rate: string;
  deleted_by: DeletedBy;
  source_import_id: number | null;
  source_file_name: string | null;
  created_at: string;
  updated_at: string;
}

export interface TransactionPage {
  transactions: Transaction[];
  total_count: number;
  included_count: number;
  total_minor: number;
  limit: number;
  offset: number;
}

export type PendingFilter = "all" | "posted" | "pending";

export interface TransactionQuery {
  user_id?: number;
  account_id?: number;
  label_id?: number;
  direction?: LabelKind;
  unlabeled?: boolean;
  from?: string;
  to?: string;
  q?: string;
  excluded?: boolean;
  pending?: PendingFilter;
  needs_review?: boolean;
  reviewed?: boolean;
  limit?: number;
  offset?: number;
  sort?: SortOption;
}

export interface TransactionCreate {
  account_id: number;
  posted_on: string;
  transacted_on?: string | null;
  amount_minor: number;
  currency?: string;
  payee: string;
  memo: string;
  label_id?: number | null;
  excluded: boolean;
}

export interface TransactionPatch {
  account_id?: number;
  posted_on?: string;
  transacted_on?: string | null;
  amount_minor?: number;
  payee?: string;
  memo?: string;
  label_id?: number | null;
  excluded?: boolean;
  reviewed?: boolean;
}

export interface CategorySpend {
  label_id: number | null;
  label_name: string;
  spend_minor: number;
  transaction_count: number;
  monthly_budget_minor: number | null;
  remaining_minor: number | null;
  over_budget: boolean;
  over_budget_by_minor: number;
  share_pct: number;
}

export interface CategoryIncome {
  label_id: number | null;
  label_name: string;
  income_minor: number;
  transaction_count: number;
  share_pct: number;
}

export interface MerchantSpend {
  payee: string;
  spend_minor: number;
  transaction_count: number;
}

export interface Dashboard {
  month: string;
  days: number;
  money_in: number;
  money_out: number;
  net: number;
  transaction_count: number;
  expense_count: number;
  average_daily: number;
  largest_expense: number;
  categories: CategorySpend[];
  income_categories: CategoryIncome[];
  merchants: MerchantSpend[];
  recent: Transaction[];
  total_budget_minor: number;
  budget_count: number;
  budgeted_spend_minor: number;
  unbudgeted_spend_minor: number;
  budget_pct: number;
  over_budget_count: number;
  over_budget_minor: number;
  needs_review_count: number;
  includes_pending: boolean;
}

export interface Budget {
  label_id: number;
  label_name?: string;
  amount_minor: number;
  updated_at: string;
}

export interface ImportRecord {
  id: number;
  account_id: number;
  account_name?: string;
  file_name: string;
  stored_path: string;
  sha256: string;
  format: string;
  period_start: string | null;
  period_end: string | null;
  row_count: number;
  imported_at: string;
}

export interface ApiErrorPayload {
  error: {
    code: string;
    message: string;
  };
}

export type PlaidItemStatus = "active" | "login_required" | "error" | "revoked";

export interface PlaidLinkToken {
  link_token: string;
  expiration: string;
}

export interface PlaidSyncSummary {
  state?: string;
  added_count?: number;
  modified_count?: number;
  removed_count?: number;
  skipped_count?: number;
  last_error?: string;
}

export interface PlaidAccountView {
  plaid_account_id: string;
  account_id: number | null;
  name: string;
  official_name: string;
  mask: string;
  type: string;
  subtype: string;
  currency: string;
  supported: boolean;
  unsupported_reason: string;
  import_from: string | null;
  mapped: boolean;
}

export interface PlaidItemView {
  id: number;
  institution_name: string;
  status: PlaidItemStatus;
  last_synced_at: string | null;
  last_checked_at: string | null;
  last_failed_update: string | null;
  initial_update_complete: boolean;
  historical_update_complete: boolean;
  last_error: string;
  sync: PlaidSyncSummary | null;
  accounts: PlaidAccountView[];
}

export interface PlaidLinkTokenResponse {
  link_token: string;
  expiration: string;
}

export interface PlaidExchangeResponse {
  item: PlaidItemView;
  accounts: PlaidAccountView[];
}

export interface PlaidMappingInput {
  plaid_account_id: string;
  name: string;
  import_from: string;
}

export interface PlaidMapResponse {
  accounts: Account[];
  job_id?: number;
  status?: string;
}
