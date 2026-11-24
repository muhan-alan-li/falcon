import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";

import type {
  Account,
  Dashboard,
  Label,
  Session,
  TransactionPage,
} from "../api/types";
import { installDemoTransport, resetDemoState } from "./transport";

async function api<T>(path: string): Promise<T> {
  const response = await fetch(`/api/v1${path}`);
  if (!response.ok) {
    throw new Error(`${path} returned ${response.status}`);
  }
  return (await response.json()) as T;
}

describe("demo transport", () => {
  beforeAll(() => {
    window.fetch = vi.fn() as unknown as typeof fetch;
    installDemoTransport();
  });

  beforeEach(() => {
    window.localStorage.clear();
    resetDemoState();
  });

  it("serves a session with two demo users", async () => {
    const session = await api<Session>("/auth/me");
    expect(session.user.id).toBe(1);
    expect(session.users).toHaveLength(2);
    expect(session.plaid_enabled).toBe(false);
  });

  it("serves a dashboard with spending, income, and budgets", async () => {
    const page = await api<TransactionPage>("/transactions?user_id=1&limit=0");
    expect(page.total_count).toBeGreaterThan(50);
    expect(page.transactions.some((item) => !item.reviewed)).toBe(true);

    const dashboard = await api<Dashboard>("/dashboard?user_id=1");
    expect(dashboard.transaction_count).toBeGreaterThan(0);
    expect(dashboard.money_out).toBeGreaterThan(0);
    expect(dashboard.money_in).toBeGreaterThan(0);
    expect(dashboard.categories.length).toBeGreaterThan(0);
    expect(dashboard.income_categories.length).toBeGreaterThan(0);
    expect(dashboard.income_categories[0]?.label_name).toBe("Salary");
    expect(dashboard.budget_count).toBeGreaterThan(0);
  });

  it("filters transactions by money direction", async () => {
    const income = await api<TransactionPage>(
      "/transactions?user_id=1&direction=in&limit=0",
    );
    expect(income.total_count).toBeGreaterThan(0);
    expect(income.transactions.every((item) => item.amount_minor > 0)).toBe(
      true,
    );

    const spending = await api<TransactionPage>(
      "/transactions?user_id=1&direction=out&limit=0",
    );
    expect(spending.total_count).toBeGreaterThan(0);
    expect(spending.transactions.every((item) => item.amount_minor < 0)).toBe(
      true,
    );
  });

  it("supports review, labels, and budgets", async () => {
    const queue = await api<TransactionPage>(
      "/transactions?user_id=1&reviewed=0&limit=0",
    );
    const first = queue.transactions[0];
    expect(first).toBeDefined();
    if (!first) {
      return;
    }

    const patched = await fetch(`/api/v1/transactions/${first.id}`, {
      method: "PATCH",
      body: JSON.stringify({ reviewed: true, payee: "Reviewed demo row" }),
    });
    expect(patched.status).toBe(200);

    const after = await api<TransactionPage>(
      "/transactions?user_id=1&reviewed=0&limit=0",
    );
    expect(after.total_count).toBe(queue.total_count - 1);

    const created = await fetch("/api/v1/labels", {
      method: "POST",
      body: JSON.stringify({ name: "Pets", user_id: 1 }),
    });
    const label = (await created.json()) as Label;
    expect(label.id).toBeGreaterThan(0);
    expect(label.kind).toBe("out");

    const budget = await fetch(`/api/v1/budgets/${label.id}`, {
      method: "PUT",
      body: JSON.stringify({ amount_minor: 5000 }),
    });
    expect(budget.status).toBe(200);
  });

  it("keeps budgets on money out labels", async () => {
    const created = await fetch("/api/v1/labels", {
      method: "POST",
      body: JSON.stringify({ name: "Bonus", user_id: 1, kind: "in" }),
    });
    expect(created.status).toBe(201);
    const label = (await created.json()) as Label;
    expect(label.kind).toBe("in");

    const budget = await fetch(`/api/v1/budgets/${label.id}`, {
      method: "PUT",
      body: JSON.stringify({ amount_minor: 5000 }),
    });
    expect(budget.status).toBe(400);
  });

  it("creates a manual account", async () => {
    const created = await fetch("/api/v1/accounts", {
      method: "POST",
      body: JSON.stringify({
        user_id: 1,
        name: "Cash Wallet",
        type: "chequing",
        currency: "cad",
        format: "",
      }),
    });
    expect(created.status).toBe(201);
    const account = (await created.json()) as Account;
    expect(account.currency).toBe("CAD");
    expect(account.plaid_linked).toBe(false);

    const list = await api<{ accounts: Account[] }>("/accounts?user_id=1");
    expect(list.accounts.some((item) => item.id === account.id)).toBe(true);
  });

  it("resets the demo state", async () => {
    const before = await api<TransactionPage>(
      "/transactions?user_id=1&reviewed=0&limit=0",
    );
    const first = before.transactions[0];
    if (!first) {
      return;
    }
    await fetch(`/api/v1/transactions/${first.id}`, {
      method: "PATCH",
      body: JSON.stringify({ reviewed: true }),
    });
    resetDemoState();
    const after = await api<TransactionPage>(
      "/transactions?user_id=1&reviewed=0&limit=0",
    );
    expect(after.total_count).toBe(before.total_count);
  });
});
