export type AccountType = "chequing" | "savings" | "credit_card";

export type SortOption = "date_desc" | "date_asc" | "amount_desc" | "amount_asc";

export interface Account {
  id: number;
  space_id: number;
  name: string;
  type: AccountType;
  currency: string;
  format: string;
  created_at: string;
}

export interface Format {
  id: string;
  label: string;
}

export interface Label {
  id: number;
  space_id: number;
  name: string;
  created_at: string;
}

export type SpaceKind = "personal" | "shared";

export interface Space {
  id: number;
  kind: SpaceKind;
  name: string;
}

export interface User {
  id: number;
  name: string;
  email: string;
}

export interface Session {
  user: User;
  spaces: Space[];
}

export interface LabelWithCount extends Label {
  transaction_count: number;
}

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

export interface TransactionQuery {
  space_id?: number;
  account_id?: number;
  label_id?: number;
  unlabeled?: boolean;
  from?: string;
  to?: string;
  q?: string;
  excluded?: boolean;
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
  merchants: MerchantSpend[];
  recent: Transaction[];
  total_budget_minor: number;
  budget_count: number;
  budgeted_spend_minor: number;
  unbudgeted_spend_minor: number;
  budget_pct: number;
  over_budget_count: number;
  over_budget_minor: number;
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
