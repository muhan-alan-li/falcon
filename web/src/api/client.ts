import type {
  Account,
  AccountType,
  ApiErrorPayload,
  Budget,
  Dashboard,
  Format,
  ImportRecord,
  Label,
  LabelWithCount,
  Session,
  Transaction,
  TransactionCreate,
  TransactionPage,
  TransactionPatch,
  TransactionQuery,
} from "./types";

const BASE = "/api/v1";

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

type QueryValue = string | number | boolean | null | undefined;

export function toQuery(params: Record<string, QueryValue>): string {
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value === undefined || value === null || value === "") {
      continue;
    }
    if (typeof value === "boolean") {
      search.set(key, value ? "1" : "0");
      continue;
    }
    search.set(key, String(value));
  }
  const text = search.toString();
  return text === "" ? "" : "?" + text;
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  headers.set("Accept", "application/json");
  const isFormData =
    typeof FormData !== "undefined" && init.body instanceof FormData;
  if (init.body !== undefined && !isFormData && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  let response: Response;
  try {
    response = await fetch(BASE + path, { ...init, headers });
  } catch {
    throw new ApiError(0, "network_error", "The server did not respond.");
  }
  const text = await response.text();
  if (!response.ok) {
    let code = "internal_error";
    let message = "The request failed.";
    if (text !== "") {
      try {
        const body = JSON.parse(text) as ApiErrorPayload;
        if (body.error) {
          code = body.error.code;
          message = body.error.message;
        }
      } catch {
        message = text;
      }
    }
    throw new ApiError(response.status, code, message);
  }
  if (response.status === 204 || text === "") {
    return undefined as T;
  }
  return JSON.parse(text) as T;
}

export function apiErrorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    return error.message;
  }
  if (error instanceof Error) {
    return error.message;
  }
  return "The request failed.";
}

function transactionQuery(query: TransactionQuery): string {
  return toQuery({
    account_id: query.account_id,
    label_id: query.label_id,
    unlabeled: query.unlabeled ? "1" : undefined,
    from: query.from,
    to: query.to,
    q: query.q,
    excluded: query.excluded === undefined ? undefined : String(query.excluded),
    limit: query.limit,
    offset: query.offset,
    sort: query.sort,
  });
}

export const api = {
  me(signal?: AbortSignal): Promise<Session> {
    return request<Session>("/auth/me", { signal });
  },

  listAccounts(spaceId: number, signal?: AbortSignal): Promise<Account[]> {
    return request<{ accounts: Account[] }>(
      "/accounts" + toQuery({ space_id: spaceId }),
      { signal },
    ).then((body) => body.accounts);
  },

  createAccount(input: {
    space_id: number;
    name: string;
    type: AccountType;
    currency: string;
    format: string;
  }): Promise<Account> {
    return request<Account>("/accounts", {
      method: "POST",
      body: JSON.stringify(input),
    });
  },

  listFormats(signal?: AbortSignal): Promise<Format[]> {
    return request<{ formats: Format[] }>("/formats", { signal }).then(
      (body) => body.formats,
    );
  },

  listLabels(spaceId: number, signal?: AbortSignal): Promise<LabelWithCount[]> {
    return request<{ labels: LabelWithCount[] }>(
      "/labels" + toQuery({ space_id: spaceId }),
      { signal },
    ).then((body) => body.labels);
  },

  createLabel(name: string, spaceId: number): Promise<Label> {
    return request<Label>("/labels", {
      method: "POST",
      body: JSON.stringify({ name, space_id: spaceId }),
    });
  },

  renameLabel(id: number, name: string): Promise<Label> {
    return request<Label>(`/labels/${id}`, {
      method: "PATCH",
      body: JSON.stringify({ name }),
    });
  },

  deleteLabel(id: number): Promise<void> {
    return request<void>(`/labels/${id}`, { method: "DELETE" });
  },

  listTransactions(query: TransactionQuery, signal?: AbortSignal): Promise<TransactionPage> {
    return request<TransactionPage>("/transactions" + transactionQuery(query), { signal });
  },

  getTransaction(id: number, signal?: AbortSignal): Promise<Transaction> {
    return request<Transaction>(`/transactions/${id}`, { signal });
  },

  createTransaction(input: TransactionCreate): Promise<Transaction> {
    return request<Transaction>("/transactions", {
      method: "POST",
      body: JSON.stringify(input),
    });
  },

  updateTransaction(id: number, patch: TransactionPatch): Promise<Transaction> {
    return request<Transaction>(`/transactions/${id}`, {
      method: "PATCH",
      body: JSON.stringify(patch),
    });
  },

  deleteTransaction(id: number): Promise<void> {
    return request<void>(`/transactions/${id}`, { method: "DELETE" });
  },

  bulkDeleteTransactions(ids: number[]): Promise<{ deleted: number }> {
    return request<{ deleted: number }>("/transactions/bulk-delete", {
      method: "POST",
      body: JSON.stringify({ ids }),
    });
  },

  dashboard(
    spaceId: number,
    month?: string,
    accountId?: number,
    signal?: AbortSignal,
  ): Promise<Dashboard> {
    return request<Dashboard>(
      "/dashboard" + toQuery({ space_id: spaceId, month, account_id: accountId }),
      { signal },
    );
  },

  listBudgets(spaceId: number, signal?: AbortSignal): Promise<Budget[]> {
    return request<{ budgets: Budget[] }>(
      "/budgets" + toQuery({ space_id: spaceId }),
      { signal },
    ).then((body) => body.budgets);
  },

  setBudget(labelId: number, amountMinor: number): Promise<Budget> {
    return request<Budget>(`/budgets/${labelId}`, {
      method: "PUT",
      body: JSON.stringify({ amount_minor: amountMinor }),
    });
  },

  deleteBudget(labelId: number): Promise<void> {
    return request<void>(`/budgets/${labelId}`, { method: "DELETE" });
  },

  listImports(spaceId: number, signal?: AbortSignal): Promise<ImportRecord[]> {
    return request<{ imports: ImportRecord[] }>(
      "/imports" + toQuery({ space_id: spaceId }),
      { signal },
    ).then((body) => body.imports);
  },

  importStatement(input: {
    file: File;
    accountId: number;
    periodStart: string;
    periodEnd: string;
  }): Promise<{ import: ImportRecord; row_count: number }> {
    const body = new FormData();
    body.append("file", input.file);
    body.append("account_id", String(input.accountId));
    body.append("period_start", input.periodStart);
    body.append("period_end", input.periodEnd);
    return request<{ import: ImportRecord; row_count: number }>("/imports", {
      method: "POST",
      body,
    });
  },
};
