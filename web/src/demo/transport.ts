import type {
  Account,
  Budget,
  CategoryIncome,
  CategorySpend,
  Dashboard,
  Label,
  LabelKind,
  LabelWithCount,
  MerchantSpend,
  Session,
  Transaction,
  TransactionPage,
  User,
} from "../api/types";
import { createDemoState, DEMO_STATE_VERSION, type DemoState } from "./data";

const STORAGE_KEY = "budget-demo-state-v2";
const API_PREFIX = "/api/v1/";

let state: DemoState | null = null;
let originalFetch: typeof window.fetch | null = null;

function currentState(): DemoState {
  if (state) {
    return state;
  }
  const raw = window.localStorage.getItem(STORAGE_KEY);
  if (raw !== null) {
    try {
      const parsed = JSON.parse(raw) as DemoState;
      if (
        parsed.version === DEMO_STATE_VERSION &&
        Array.isArray(parsed.transactions)
      ) {
        state = parsed;
        return state;
      }
    } catch {
      // A damaged demo store is replaced with fresh sample data.
    }
  }
  state = createDemoState(new Date());
  saveState();
  return state;
}

function saveState(): void {
  if (state) {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(state));
  }
}

export function resetDemoState(): void {
  state = createDemoState(new Date());
  saveState();
}

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function noContent(): Response {
  return new Response(null, { status: 204 });
}

function fail(code: string, message: string, status: number): Response {
  return json({ error: { code, message } }, status);
}

function notFound(): Response {
  return fail("not_found", "Unknown demo endpoint.", 404);
}

function intParam(value: string | null): number | undefined {
  if (value === null || !/^\d+$/.test(value)) {
    return undefined;
  }
  const parsed = Number(value);
  return Number.isSafeInteger(parsed) ? parsed : undefined;
}

function boolParam(value: string | null): boolean | undefined {
  if (value === "1" || value === "true") {
    return true;
  }
  if (value === "0" || value === "false") {
    return false;
  }
  return undefined;
}

function ownerOf(data: DemoState, accountId: number): number | undefined {
  return data.accounts.find((account) => account.id === accountId)?.user_id;
}

function decorate(data: DemoState, transaction: Transaction): Transaction {
  const account = data.accounts.find(
    (item) => item.id === transaction.account_id,
  );
  const label =
    transaction.label_id === null
      ? null
      : data.labels.find((item) => item.id === transaction.label_id);
  return {
    ...transaction,
    account_name: account?.name ?? "",
    label_name: transaction.label_id === null ? null : (label?.name ?? null),
  };
}

function decorateBudget(data: DemoState, budget: Budget): Budget {
  const label = data.labels.find((item) => item.id === budget.label_id);
  return { ...budget, label_name: label?.name ?? "" };
}

function labelKindOf(
  data: DemoState,
  transaction: Transaction,
): LabelKind | null {
  if (transaction.label_id === null) {
    return null;
  }
  return (
    data.labels.find((label) => label.id === transaction.label_id)?.kind ??
    "out"
  );
}

// A labelled row follows its label kind. An unlabelled row follows the amount
// sign. This matches the direction rule in the real transaction query.
function isSpendRow(data: DemoState, transaction: Transaction): boolean {
  const kind = labelKindOf(data, transaction);
  return kind === "out" || (kind === null && transaction.amount_minor < 0);
}

function isIncomeRow(data: DemoState, transaction: Transaction): boolean {
  const kind = labelKindOf(data, transaction);
  return kind === "in" || (kind === null && transaction.amount_minor > 0);
}

function compareTransactions(
  sort: string,
): (a: Transaction, b: Transaction) => number {
  switch (sort) {
    case "date_asc":
      return (a, b) => a.posted_on.localeCompare(b.posted_on) || a.id - b.id;
    case "amount_desc":
      return (a, b) => b.amount_minor - a.amount_minor || b.id - a.id;
    case "amount_asc":
      return (a, b) => a.amount_minor - b.amount_minor || a.id - b.id;
    default:
      return (a, b) => b.posted_on.localeCompare(a.posted_on) || b.id - a.id;
  }
}

function listTransactions(
  data: DemoState,
  params: URLSearchParams,
): TransactionPage {
  const userId = intParam(params.get("user_id"));
  const accountId = intParam(params.get("account_id"));
  const labelId = intParam(params.get("label_id"));
  const direction = params.get("direction");
  const unlabeled = params.get("unlabeled") === "1";
  const from = params.get("from") ?? "";
  const to = params.get("to") ?? "";
  const query = (params.get("q") ?? "").toLowerCase();
  const excluded = boolParam(params.get("excluded"));
  const pending = boolParam(params.get("pending"));
  const needsReview = boolParam(params.get("needs_review"));
  const reviewed = boolParam(params.get("reviewed"));
  const sort = params.get("sort") ?? "date_desc";

  let rows = data.transactions.filter(
    (transaction) => transaction.deleted_at === null,
  );
  if (userId !== undefined) {
    rows = rows.filter(
      (transaction) => ownerOf(data, transaction.account_id) === userId,
    );
  }
  if (accountId !== undefined) {
    rows = rows.filter((transaction) => transaction.account_id === accountId);
  }
  if (labelId !== undefined) {
    rows = rows.filter((transaction) => transaction.label_id === labelId);
  }
  if (direction === "in") {
    rows = rows.filter((transaction) => transaction.amount_minor > 0);
  }
  if (direction === "out") {
    rows = rows.filter((transaction) => transaction.amount_minor < 0);
  }
  if (unlabeled) {
    rows = rows.filter((transaction) => transaction.label_id === null);
  }
  if (from !== "") {
    rows = rows.filter((transaction) => transaction.posted_on >= from);
  }
  if (to !== "") {
    rows = rows.filter((transaction) => transaction.posted_on <= to);
  }
  if (query !== "") {
    rows = rows.filter(
      (transaction) =>
        transaction.payee.toLowerCase().includes(query) ||
        transaction.memo.toLowerCase().includes(query),
    );
  }
  if (excluded !== undefined) {
    rows = rows.filter((transaction) => transaction.excluded === excluded);
  }
  if (pending !== undefined) {
    rows = rows.filter((transaction) => transaction.pending === pending);
  }
  if (needsReview !== undefined) {
    rows = rows.filter(
      (transaction) => transaction.needs_review === needsReview,
    );
  }
  if (reviewed !== undefined) {
    rows = rows.filter((transaction) => transaction.reviewed === reviewed);
  }

  const totalCount = rows.length;
  const included = rows.filter(
    (transaction) => !transaction.excluded && !transaction.needs_review,
  );
  const includedCount = included.length;
  const totalMinor = included.reduce(
    (sum, transaction) => sum + transaction.amount_minor,
    0,
  );

  const ordered = [...rows].sort(compareTransactions(sort));
  const rawLimit = intParam(params.get("limit"));
  const limit =
    params.get("limit") === "0" ? 0 : Math.min(500, rawLimit ?? 100);
  const offset = intParam(params.get("offset")) ?? 0;
  const page =
    limit === 0 ? ordered.slice(offset) : ordered.slice(offset, offset + limit);

  return {
    transactions: page.map((transaction) => decorate(data, transaction)),
    total_count: totalCount,
    included_count: includedCount,
    total_minor: totalMinor,
    limit,
    offset,
  };
}

function monthsWithData(
  data: DemoState,
  userId: number,
  accountId?: number,
): string[] {
  const months = new Set<string>();
  for (const transaction of data.transactions) {
    if (
      transaction.deleted_at !== null ||
      transaction.excluded ||
      transaction.needs_review ||
      ownerOf(data, transaction.account_id) !== userId ||
      (accountId !== undefined && transaction.account_id !== accountId)
    ) {
      continue;
    }
    months.add(transaction.posted_on.slice(0, 7));
  }
  return [...months].sort().reverse();
}

function buildDashboard(
  data: DemoState,
  userId: number,
  month: string,
  accountId?: number,
): Dashboard {
  const year = Number(month.slice(0, 4));
  const monthNumber = Number(month.slice(5, 7));
  const days = new Date(year, monthNumber, 0).getDate();
  const from = `${month}-01`;
  const next = new Date(year, monthNumber, 1);
  const toExclusive = `${next.getFullYear()}-${String(next.getMonth() + 1).padStart(2, "0")}-01`;

  const rows = data.transactions.filter(
    (transaction) =>
      transaction.deleted_at === null &&
      transaction.posted_on >= from &&
      transaction.posted_on < toExclusive &&
      ownerOf(data, transaction.account_id) === userId &&
      (accountId === undefined || transaction.account_id === accountId),
  );
  const active = rows.filter(
    (transaction) => !transaction.excluded && !transaction.needs_review,
  );
  const moneyIn = active.reduce(
    (sum, transaction) => sum + Math.max(0, transaction.amount_minor),
    0,
  );
  const moneyOut = active.reduce(
    (sum, transaction) => sum + Math.max(0, -transaction.amount_minor),
    0,
  );
  const net = active.reduce(
    (sum, transaction) => sum + transaction.amount_minor,
    0,
  );
  const smallest = active.reduce(
    (best, transaction) => Math.min(best, transaction.amount_minor),
    0,
  );

  const dashboard: Dashboard = {
    month,
    days,
    money_in: moneyIn,
    money_out: moneyOut,
    net,
    transaction_count: active.length,
    expense_count: active.filter((transaction) => transaction.amount_minor < 0)
      .length,
    average_daily: Math.trunc(moneyOut / days),
    largest_expense: -smallest,
    categories: [],
    income_categories: [],
    merchants: [],
    recent: [],
    total_budget_minor: 0,
    budget_count: 0,
    budgeted_spend_minor: 0,
    unbudgeted_spend_minor: 0,
    budget_pct: 0,
    over_budget_count: 0,
    over_budget_minor: 0,
    needs_review_count: rows.filter((transaction) => transaction.needs_review)
      .length,
    includes_pending: rows.some((transaction) => transaction.pending),
  };

  const spendByLabel = new Map<
    number | null,
    { spend: number; count: number }
  >();
  const incomeByLabel = new Map<
    number | null,
    { income: number; count: number }
  >();
  for (const transaction of active) {
    if (isSpendRow(data, transaction)) {
      const entry = spendByLabel.get(transaction.label_id) ?? {
        spend: 0,
        count: 0,
      };
      entry.spend += -transaction.amount_minor;
      entry.count += 1;
      spendByLabel.set(transaction.label_id, entry);
    }
    if (isIncomeRow(data, transaction)) {
      const entry = incomeByLabel.get(transaction.label_id) ?? {
        income: 0,
        count: 0,
      };
      entry.income += transaction.amount_minor;
      entry.count += 1;
      incomeByLabel.set(transaction.label_id, entry);
    }
  }

  const budgets = new Map<number, Budget>();
  for (const budget of data.budgets) {
    const label = data.labels.find((item) => item.id === budget.label_id);
    if (label?.user_id === userId && label.kind === "out") {
      budgets.set(budget.label_id, budget);
    }
  }

  const categories: CategorySpend[] = [];
  const seen = new Set<number>();
  for (const [labelId, entry] of spendByLabel) {
    const label =
      labelId === null ? null : data.labels.find((item) => item.id === labelId);
    const category: CategorySpend = {
      label_id: labelId,
      label_name: label?.name ?? "Unlabeled",
      spend_minor: entry.spend,
      transaction_count: entry.count,
      monthly_budget_minor: null,
      remaining_minor: null,
      over_budget: false,
      over_budget_by_minor: 0,
      share_pct: 0,
    };
    if (labelId !== null) {
      seen.add(labelId);
      const budget = budgets.get(labelId);
      if (budget) {
        category.monthly_budget_minor = budget.amount_minor;
        category.remaining_minor = budget.amount_minor - entry.spend;
        category.over_budget = entry.spend > budget.amount_minor;
        if (category.over_budget) {
          category.over_budget_by_minor = entry.spend - budget.amount_minor;
        }
      }
    }
    categories.push(category);
  }
  for (const [labelId, budget] of budgets) {
    if (seen.has(labelId)) {
      continue;
    }
    const label = data.labels.find((item) => item.id === labelId);
    categories.push({
      label_id: labelId,
      label_name: label?.name ?? "",
      spend_minor: 0,
      transaction_count: 0,
      monthly_budget_minor: budget.amount_minor,
      remaining_minor: budget.amount_minor,
      over_budget: false,
      over_budget_by_minor: 0,
      share_pct: 0,
    });
  }
  categories.sort((a, b) =>
    a.spend_minor === b.spend_minor
      ? a.label_name.localeCompare(b.label_name)
      : b.spend_minor - a.spend_minor,
  );

  const totalSpend = categories.reduce(
    (sum, category) => sum + category.spend_minor,
    0,
  );
  for (const category of categories) {
    if (totalSpend > 0 && category.spend_minor > 0) {
      category.share_pct = Math.trunc(
        (category.spend_minor * 100 + Math.trunc(totalSpend / 2)) / totalSpend,
      );
    }
    if (category.monthly_budget_minor !== null) {
      dashboard.budget_count += 1;
      dashboard.total_budget_minor += category.monthly_budget_minor;
      dashboard.budgeted_spend_minor += category.spend_minor;
      if (category.over_budget) {
        dashboard.over_budget_count += 1;
        dashboard.over_budget_minor += category.over_budget_by_minor;
      }
    } else {
      dashboard.unbudgeted_spend_minor += category.spend_minor;
    }
  }
  if (dashboard.total_budget_minor > 0) {
    const rounded =
      (dashboard.budgeted_spend_minor * 100 +
        Math.trunc(dashboard.total_budget_minor / 2)) /
      dashboard.total_budget_minor;
    dashboard.budget_pct = Math.max(0, Math.min(100, Math.trunc(rounded)));
  }
  dashboard.categories = categories;

  const incomeCategories: CategoryIncome[] = [...incomeByLabel].map(
    ([labelId, entry]) => {
      const label =
        labelId === null
          ? null
          : data.labels.find((item) => item.id === labelId);
      return {
        label_id: labelId,
        label_name: label?.name ?? "Unlabeled",
        income_minor: entry.income,
        transaction_count: entry.count,
        share_pct: 0,
      };
    },
  );
  incomeCategories.sort((a, b) =>
    a.income_minor === b.income_minor
      ? a.label_name.localeCompare(b.label_name)
      : b.income_minor - a.income_minor,
  );
  const totalIncome = incomeCategories.reduce(
    (sum, category) => sum + category.income_minor,
    0,
  );
  for (const category of incomeCategories) {
    if (totalIncome > 0 && category.income_minor > 0) {
      category.share_pct = Math.trunc(
        (category.income_minor * 100 + Math.trunc(totalIncome / 2)) /
          totalIncome,
      );
    }
  }
  dashboard.income_categories = incomeCategories;

  const spendByPayee = new Map<string, { spend: number; count: number }>();
  for (const transaction of active) {
    if (transaction.amount_minor >= 0) {
      continue;
    }
    const entry = spendByPayee.get(transaction.payee) ?? { spend: 0, count: 0 };
    entry.spend += -transaction.amount_minor;
    entry.count += 1;
    spendByPayee.set(transaction.payee, entry);
  }
  dashboard.merchants = [...spendByPayee]
    .map(([payee, entry]): MerchantSpend => ({
      payee,
      spend_minor: entry.spend,
      transaction_count: entry.count,
    }))
    .sort(
      (a, b) => b.spend_minor - a.spend_minor || a.payee.localeCompare(b.payee),
    )
    .slice(0, 3);

  const recentParams = new URLSearchParams({
    user_id: String(userId),
    from,
    to: `${month}-${String(days).padStart(2, "0")}`,
    excluded: "false",
    sort: "date_desc",
    limit: "5",
  });
  if (accountId !== undefined) {
    recentParams.set("account_id", String(accountId));
  }
  dashboard.recent = listTransactions(data, recentParams).transactions;

  return dashboard;
}

function labelsWithCounts(data: DemoState, userId: number): LabelWithCount[] {
  return data.labels
    .filter((label) => label.user_id === userId)
    .map((label) => ({
      ...label,
      transaction_count: data.transactions.filter(
        (transaction) =>
          transaction.deleted_at === null && transaction.label_id === label.id,
      ).length,
    }));
}

function sessionFrom(data: DemoState): Session {
  return {
    user: data.users[0] as User,
    users: data.users,
    plaid_enabled: false,
    connections_enabled: false,
  };
}

async function readBody(init?: RequestInit): Promise<Record<string, unknown>> {
  if (typeof init?.body !== "string") {
    return {};
  }
  try {
    const parsed = JSON.parse(init.body) as Record<string, unknown>;
    return parsed;
  } catch {
    return {};
  }
}

function stamp(): string {
  return new Date().toISOString();
}

function findTransaction(data: DemoState, id: number): Transaction | undefined {
  return data.transactions.find(
    (transaction) => transaction.id === id && transaction.deleted_at === null,
  );
}

function route(
  method: string,
  path: string,
  params: URLSearchParams,
  body: Record<string, unknown>,
): Response {
  const data = currentState();

  if (method === "GET" && path === "auth/me") {
    return json(sessionFrom(data));
  }
  if (method === "GET" && path === "accounts") {
    const userId = intParam(params.get("user_id"));
    const accounts = data.accounts.filter(
      (account) => userId === undefined || account.user_id === userId,
    );
    return json({ accounts });
  }
  if (method === "POST" && path === "accounts") {
    const userId =
      intParam(
        typeof body.user_id === "number" ? String(body.user_id) : null,
      ) ?? 1;
    const name = typeof body.name === "string" ? body.name.trim() : "";
    const type = typeof body.type === "string" ? body.type : "";
    const currency =
      typeof body.currency === "string"
        ? body.currency.trim().toUpperCase()
        : "";
    const format = typeof body.format === "string" ? body.format.trim() : "";
    if (name === "" || name.length > 60) {
      return fail("validation_error", "name is required", 400);
    }
    if (type !== "chequing" && type !== "savings" && type !== "credit_card") {
      return fail(
        "validation_error",
        "type must be chequing, savings, or credit_card",
        400,
      );
    }
    if (!/^[A-Z]{3}$/.test(currency)) {
      return fail("validation_error", "currency must be three letters", 400);
    }
    if (format !== "" && format !== "amex_ca" && format !== "wealthsimple_ca") {
      return fail("validation_error", `unknown format ${format}`, 400);
    }
    const account: Account = {
      id: data.nextAccountId,
      user_id: userId,
      name,
      type: type as Account["type"],
      currency,
      format,
      plaid_linked: false,
      created_at: stamp(),
    };
    data.nextAccountId += 1;
    data.accounts.push(account);
    return json(account, 201);
  }
  if (method === "GET" && path === "labels") {
    const userId = intParam(params.get("user_id")) ?? 1;
    return json({ labels: labelsWithCounts(data, userId) });
  }
  if (method === "GET" && path === "budgets") {
    const userId = intParam(params.get("user_id")) ?? 1;
    const labelIds = new Set(
      data.labels
        .filter((label) => label.user_id === userId)
        .map((label) => label.id),
    );
    return json({
      budgets: data.budgets
        .filter((budget) => labelIds.has(budget.label_id))
        .map((budget) => decorateBudget(data, budget)),
    });
  }
  if (method === "GET" && path === "formats") {
    return json({ formats: [] });
  }
  if (method === "GET" && path === "transactions") {
    return json(listTransactions(data, params));
  }
  if (method === "GET" && path.startsWith("transactions/")) {
    const id = intParam(path.slice("transactions/".length));
    const transaction =
      id === undefined ? undefined : findTransaction(data, id);
    return transaction ? json(decorate(data, transaction)) : notFound();
  }
  if (method === "GET" && path === "dashboard/months") {
    const userId = intParam(params.get("user_id")) ?? 1;
    const accountId = intParam(params.get("account_id"));
    return json({ months: monthsWithData(data, userId, accountId) });
  }
  if (method === "GET" && path === "dashboard") {
    const userId = intParam(params.get("user_id")) ?? 1;
    const accountId = intParam(params.get("account_id"));
    const requested = params.get("month") ?? "";
    const month = /^\d{4}-(0[1-9]|1[0-2])$/.test(requested)
      ? requested
      : (monthsWithData(data, userId, accountId)[0] ??
        new Date().toISOString().slice(0, 7));
    return json(buildDashboard(data, userId, month, accountId));
  }
  if (method === "GET" && path === "imports") {
    return json({ imports: [] });
  }
  if (path.startsWith("plaid/")) {
    return fail("plaid_disabled", "Plaid is disabled in the demo.", 404);
  }

  if (method === "POST" && path === "labels") {
    const name = typeof body.name === "string" ? body.name.trim() : "";
    const userId =
      intParam(
        typeof body.user_id === "number" ? String(body.user_id) : null,
      ) ?? 1;
    if (name === "") {
      return fail("invalid_name", "Enter a label name.", 400);
    }
    const rawKind = body.kind;
    if (
      rawKind !== undefined &&
      rawKind !== null &&
      rawKind !== "in" &&
      rawKind !== "out"
    ) {
      return fail("validation_error", "kind must be out or in", 400);
    }
    const kind: LabelKind = rawKind === "in" ? "in" : "out";
    if (
      data.labels.some(
        (label) => label.user_id === userId && label.name === name,
      )
    ) {
      return fail(
        "duplicate_name",
        "A label with this name already exists.",
        409,
      );
    }
    const label: Label = {
      id: data.nextLabelId,
      user_id: userId,
      name,
      kind,
      created_at: stamp(),
    };
    data.nextLabelId += 1;
    data.labels.push(label);
    return json(label, 201);
  }
  if (method === "PATCH" && path.startsWith("labels/")) {
    const id = intParam(path.slice("labels/".length));
    const label =
      id === undefined ? undefined : data.labels.find((item) => item.id === id);
    const name = typeof body.name === "string" ? body.name.trim() : "";
    if (!label) {
      return notFound();
    }
    if (name === "") {
      return fail("invalid_name", "Enter a label name.", 400);
    }
    if (
      data.labels.some(
        (item) =>
          item.id !== id &&
          item.user_id === label.user_id &&
          item.name === name,
      )
    ) {
      return fail(
        "duplicate_name",
        "A label with this name already exists.",
        409,
      );
    }
    label.name = name;
    return json(label);
  }
  if (method === "DELETE" && path.startsWith("labels/")) {
    const id = intParam(path.slice("labels/".length));
    const index =
      id === undefined ? -1 : data.labels.findIndex((item) => item.id === id);
    if (index < 0) {
      return notFound();
    }
    data.labels.splice(index, 1);
    data.budgets = data.budgets.filter((budget) => budget.label_id !== id);
    for (const transaction of data.transactions) {
      if (transaction.label_id === id) {
        transaction.label_id = null;
        transaction.label_name = null;
      }
    }
    return noContent();
  }
  if (method === "PUT" && path.startsWith("budgets/")) {
    const labelId = intParam(path.slice("budgets/".length));
    const amount =
      typeof body.amount_minor === "number" ? body.amount_minor : Number.NaN;
    if (labelId === undefined || !Number.isSafeInteger(amount) || amount < 0) {
      return fail("invalid_budget", "Enter a valid budget.", 400);
    }
    const label = data.labels.find((item) => item.id === labelId);
    if (!label) {
      return notFound();
    }
    if (label.kind !== "out") {
      return fail(
        "validation_error",
        "label_id: budget needs a money out label",
        400,
      );
    }
    const existing = data.budgets.find((budget) => budget.label_id === labelId);
    if (existing) {
      existing.amount_minor = amount;
      existing.updated_at = stamp();
      return json(decorateBudget(data, existing));
    }
    const budget: Budget = {
      label_id: labelId,
      label_name: "",
      amount_minor: amount,
      updated_at: stamp(),
    };
    data.budgets.push(budget);
    return json(decorateBudget(data, budget));
  }
  if (method === "DELETE" && path.startsWith("budgets/")) {
    const labelId = intParam(path.slice("budgets/".length));
    const index = data.budgets.findIndex(
      (budget) => budget.label_id === labelId,
    );
    if (index < 0) {
      return notFound();
    }
    data.budgets.splice(index, 1);
    return noContent();
  }
  if (method === "POST" && path === "transactions/bulk-delete") {
    const ids = Array.isArray(body.ids) ? body.ids : [];
    let deleted = 0;
    for (const rawId of ids) {
      const id = typeof rawId === "number" ? rawId : Number.NaN;
      const transaction = findTransaction(data, id);
      if (transaction) {
        transaction.deleted_at = stamp();
        transaction.deleted_by = "user";
        deleted += 1;
      }
    }
    return json({ deleted });
  }
  if (method === "POST" && path === "transactions") {
    const accountId = typeof body.account_id === "number" ? body.account_id : 0;
    const account = data.accounts.find((item) => item.id === accountId);
    if (!account) {
      return fail("invalid_account", "Choose an account.", 400);
    }
    const postedOn = typeof body.posted_on === "string" ? body.posted_on : "";
    const amount =
      typeof body.amount_minor === "number" ? body.amount_minor : Number.NaN;
    if (
      !/^\d{4}-\d{2}-\d{2}$/.test(postedOn) ||
      !Number.isSafeInteger(amount)
    ) {
      return fail("invalid_transaction", "Enter a valid date and amount.", 400);
    }
    const labelId = typeof body.label_id === "number" ? body.label_id : null;
    const now = stamp();
    const transaction: Transaction = {
      id: data.nextTransactionId,
      account_id: accountId,
      account_name: "",
      external_id: null,
      posted_on: postedOn,
      transacted_on:
        typeof body.transacted_on === "string" ? body.transacted_on : null,
      amount_minor: amount,
      currency: typeof body.currency === "string" ? body.currency : "CAD",
      payee: typeof body.payee === "string" ? body.payee.trim() : "",
      memo: typeof body.memo === "string" ? body.memo.trim() : "",
      label_id: labelId,
      label_name: null,
      excluded: body.excluded === true,
      deleted_at: null,
      source: "manual",
      pending: false,
      reviewed: false,
      needs_review: false,
      review_reason: "",
      original_amount_minor: null,
      original_currency: "CAD",
      fx_rate: "1",
      deleted_by: "",
      source_import_id: null,
      source_file_name: null,
      created_at: now,
      updated_at: now,
    };
    data.nextTransactionId += 1;
    data.transactions.push(transaction);
    return json(decorate(data, transaction), 201);
  }
  if (method === "PATCH" && path.startsWith("transactions/")) {
    const id = intParam(path.slice("transactions/".length));
    const transaction =
      id === undefined ? undefined : findTransaction(data, id);
    if (!transaction) {
      return notFound();
    }
    if (typeof body.account_id === "number") {
      transaction.account_id = body.account_id;
    }
    if (typeof body.posted_on === "string") {
      transaction.posted_on = body.posted_on;
    }
    if ("transacted_on" in body) {
      transaction.transacted_on =
        typeof body.transacted_on === "string" ? body.transacted_on : null;
    }
    if (typeof body.amount_minor === "number") {
      transaction.amount_minor = body.amount_minor;
    }
    if (typeof body.payee === "string") {
      transaction.payee = body.payee.trim();
    }
    if (typeof body.memo === "string") {
      transaction.memo = body.memo.trim();
    }
    if ("label_id" in body) {
      transaction.label_id =
        typeof body.label_id === "number" ? body.label_id : null;
    }
    if (typeof body.excluded === "boolean") {
      transaction.excluded = body.excluded;
    }
    if (typeof body.reviewed === "boolean") {
      transaction.reviewed = body.reviewed;
    }
    transaction.updated_at = stamp();
    return json(decorate(data, transaction));
  }
  if (method === "DELETE" && path.startsWith("transactions/")) {
    const id = intParam(path.slice("transactions/".length));
    const transaction =
      id === undefined ? undefined : findTransaction(data, id);
    if (!transaction) {
      return notFound();
    }
    transaction.deleted_at = stamp();
    transaction.deleted_by = "user";
    return noContent();
  }
  if (method === "PATCH" && path.startsWith("accounts/")) {
    const id = intParam(path.slice("accounts/".length));
    const account: Account | undefined = data.accounts.find(
      (item) => item.id === id,
    );
    const name = typeof body.name === "string" ? body.name.trim() : "";
    if (!account || name === "") {
      return notFound();
    }
    account.name = name;
    return json(account);
  }
  if (method === "POST" && path === "imports") {
    return json(
      {
        import: {
          id: 1,
          account_id: 2,
          file_name: "demo-statement.csv",
          stored_path: "",
          sha256: "demo",
          format: "amex_ca",
          period_start: null,
          period_end: null,
          row_count: 0,
          imported_at: stamp(),
        },
        row_count: 0,
      },
      201,
    );
  }

  return notFound();
}

function requestUrl(input: RequestInfo | URL): URL {
  if (input instanceof URL) {
    return input;
  }
  if (typeof input === "string") {
    return new URL(input, window.location.origin);
  }
  return new URL(input.url, window.location.origin);
}

async function demoFetch(
  input: RequestInfo | URL,
  init?: RequestInit,
): Promise<Response> {
  const url = requestUrl(input);
  if (!url.pathname.startsWith(API_PREFIX)) {
    if (!originalFetch) {
      throw new Error("Demo fetch is not installed.");
    }
    return originalFetch(input, init);
  }

  const method = (
    init?.method ?? (input instanceof Request ? input.method : "GET")
  ).toUpperCase();
  const path = url.pathname.slice(API_PREFIX.length);
  const body = await readBody(init);
  const response = route(method, path, url.searchParams, body);
  if (method !== "GET") {
    saveState();
  }
  return response;
}

export function installDemoTransport(): void {
  if (originalFetch) {
    return;
  }
  originalFetch = window.fetch.bind(window);
  window.fetch = demoFetch;
}
