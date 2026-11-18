import type { PendingFilter, SortOption, TransactionQuery } from "../api/types";

export type PageSizeMode = "fit" | "5" | "10" | "20";
export type ExcludedFilter = "" | "true" | "false";
export type PendingFilterValue = PendingFilter;

export interface TransactionFilters {
  accountId: string;
  labelId: string;
  unlabeled: boolean;
  excluded: ExcludedFilter;
  pending: PendingFilterValue;
  needsReview: boolean;
  from: string;
  to: string;
  q: string;
  sort: SortOption;
  pageSize: PageSizeMode;
  select: boolean;
}

export const DEFAULT_FILTERS: TransactionFilters = {
  accountId: "",
  labelId: "",
  unlabeled: false,
  excluded: "",
  pending: "all",
  needsReview: false,
  from: "",
  to: "",
  q: "",
  sort: "date_desc",
  pageSize: "fit",
  select: false,
};

export const DEFAULT_FIT_LIMIT = 20;
export const MIN_FIT_LIMIT = 5;
export const MAX_FIT_LIMIT = 50;

const SORT_OPTIONS: SortOption[] = [
  "date_desc",
  "date_asc",
  "amount_desc",
  "amount_asc",
];

const PAGE_SIZE_OPTIONS: PageSizeMode[] = ["fit", "5", "10", "20"];
const PENDING_OPTIONS: PendingFilterValue[] = ["all", "posted", "pending"];

function positiveInt(value: string): number | undefined {
  if (!/^\d+$/.test(value)) {
    return undefined;
  }
  const parsed = Number(value);
  return parsed > 0 ? parsed : undefined;
}

export function parseFilters(params: URLSearchParams): TransactionFilters {
  const sortRaw = params.get("sort");
  const sort = SORT_OPTIONS.find((option) => option === sortRaw) ?? "date_desc";
  const pageSizeRaw = params.get("page_size");
  const pageSize =
    PAGE_SIZE_OPTIONS.find((option) => option === pageSizeRaw) ?? "fit";
  const excludedRaw = params.get("excluded");
  const excluded: ExcludedFilter =
    excludedRaw === "true" || excludedRaw === "false" ? excludedRaw : "";
  const pendingRaw = params.get("pending");
  const pending =
    PENDING_OPTIONS.find((option) => option === pendingRaw) ?? "all";
  return {
    accountId: params.get("account_id")?.trim() ?? "",
    labelId: params.get("label_id")?.trim() ?? "",
    unlabeled: params.get("unlabeled") === "1",
    excluded,
    pending,
    needsReview: params.get("needs_review") === "1",
    from: params.get("from")?.trim() ?? "",
    to: params.get("to")?.trim() ?? "",
    q: params.get("q")?.trim() ?? "",
    sort,
    pageSize,
    select: params.get("select") === "1",
  };
}

export function filtersToSearch(
  filters: TransactionFilters,
  offset: number,
): URLSearchParams {
  const params = new URLSearchParams();
  if (filters.accountId !== "") {
    params.set("account_id", filters.accountId);
  }
  if (filters.labelId !== "") {
    params.set("label_id", filters.labelId);
  }
  if (filters.unlabeled) {
    params.set("unlabeled", "1");
  }
  if (filters.excluded !== "") {
    params.set("excluded", filters.excluded);
  }
  if (filters.pending !== "all") {
    params.set("pending", filters.pending);
  }
  if (filters.needsReview) {
    params.set("needs_review", "1");
  }
  if (filters.from !== "") {
    params.set("from", filters.from);
  }
  if (filters.to !== "") {
    params.set("to", filters.to);
  }
  if (filters.q !== "") {
    params.set("q", filters.q);
  }
  if (filters.sort !== "date_desc") {
    params.set("sort", filters.sort);
  }
  if (filters.pageSize !== "fit") {
    params.set("page_size", filters.pageSize);
  }
  if (filters.select) {
    params.set("select", "1");
  }
  if (offset > 0) {
    params.set("offset", String(offset));
  }
  return params;
}

export function effectiveLimit(
  filters: TransactionFilters,
  fitLimit: number,
): number {
  if (filters.pageSize === "fit") {
    return Math.min(
      MAX_FIT_LIMIT,
      Math.max(MIN_FIT_LIMIT, Math.trunc(fitLimit)),
    );
  }
  return Number(filters.pageSize);
}

export function toApiQuery(
  filters: TransactionFilters,
  offset: number,
  limit: number,
  userId: number,
): TransactionQuery {
  const query: TransactionQuery = {
    user_id: userId,
    limit,
    offset,
    sort: filters.sort,
  };
  const accountId = positiveInt(filters.accountId);
  if (accountId !== undefined) {
    query.account_id = accountId;
  }
  const labelId = positiveInt(filters.labelId);
  if (labelId !== undefined) {
    query.label_id = labelId;
  }
  if (filters.unlabeled) {
    query.unlabeled = true;
  }
  if (filters.excluded !== "") {
    query.excluded = filters.excluded === "true";
  }
  if (filters.pending !== "all") {
    query.pending = filters.pending;
  }
  if (filters.needsReview) {
    query.needs_review = true;
  }
  if (filters.from !== "") {
    query.from = filters.from;
  }
  if (filters.to !== "") {
    query.to = filters.to;
  }
  if (filters.q !== "") {
    query.q = filters.q;
  }
  return query;
}

export function hasActiveFilters(filters: TransactionFilters): boolean {
  return (
    filters.accountId !== "" ||
    filters.labelId !== "" ||
    filters.unlabeled ||
    filters.excluded !== "" ||
    filters.pending !== "all" ||
    filters.needsReview ||
    filters.from !== "" ||
    filters.to !== "" ||
    filters.q !== "" ||
    filters.sort !== "date_desc"
  );
}

export function pageSizeLabel(mode: PageSizeMode): string {
  switch (mode) {
    case "fit":
      return "Best fit";
    case "5":
      return "5";
    case "10":
      return "10";
    case "20":
      return "20";
  }
}
