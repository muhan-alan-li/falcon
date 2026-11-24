import { afterEach, describe, expect, it, vi } from "vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { DashboardPage } from "./DashboardPage";

function json(body: unknown): Promise<Response> {
  return Promise.resolve(
    new Response(JSON.stringify(body), {
      status: 200,
      headers: { "Content-Type": "application/json" },
    }),
  );
}

const accounts = [
  {
    id: 1,
    user_id: 1,
    name: "Amex",
    type: "credit_card",
    currency: "CAD",
    format: "amex_ca",
    plaid_linked: false,
    created_at: "2026-01-01T00:00:00Z",
  },
  {
    id: 2,
    user_id: 1,
    name: "Checking",
    type: "chequing",
    currency: "CAD",
    format: "rbc_ca",
    plaid_linked: false,
    created_at: "2026-01-01T00:00:00Z",
  },
];

const dashboard = {
  month: "2026-10",
  days: 31,
  money_in: 98501,
  money_out: 119993,
  net: -21492,
  transaction_count: 40,
  expense_count: 39,
  average_daily: 3870,
  largest_expense: 11088,
  categories: [
    {
      label_id: 1,
      label_name: "Groceries",
      spend_minor: 34425,
      transaction_count: 14,
      monthly_budget_minor: 30000,
      remaining_minor: -4425,
      over_budget: true,
      over_budget_by_minor: 4425,
      share_pct: 29,
    },
  ],
  income_categories: [
    {
      label_id: 4,
      label_name: "Salary",
      income_minor: 90000,
      transaction_count: 2,
      share_pct: 91,
    },
    {
      label_id: null,
      label_name: "Unlabeled",
      income_minor: 8501,
      transaction_count: 1,
      share_pct: 9,
    },
  ],
  merchants: [
    { payee: "Corner Store", spend_minor: 11088, transaction_count: 2 },
  ],
  recent: [],
  total_budget_minor: 60000,
  budget_count: 3,
  budgeted_spend_minor: 76090,
  unbudgeted_spend_minor: 43903,
  budget_pct: 100,
  over_budget_count: 2,
  over_budget_minor: 17795,
  needs_review_count: 0,
  includes_pending: false,
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function renderDashboard(path: string) {
  render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path="/u/:userId/dashboard" element={<DashboardPage />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe("DashboardPage", () => {
  it("shows the loading state before the dashboard data", async () => {
    const fetchMock = vi.fn((input: RequestInfo | URL) => {
      const url = String(input);
      if (url.includes("/api/v1/accounts")) {
        return json({ accounts });
      }
      if (url.includes("/api/v1/dashboard/months")) {
        return json({ months: ["2026-10", "2026-09"] });
      }
      if (url.includes("/api/v1/dashboard")) {
        return json(dashboard);
      }
      if (url.includes("/api/v1/plaid/items")) {
        return json({ items: [] });
      }
      if (url.includes("/api/v1/imports")) {
        return json({ imports: [] });
      }
      return json({ error: { code: "not_found", message: "not found" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    renderDashboard("/u/1/dashboard");

    expect(screen.getByText(/Loading dashboard/)).toBeInTheDocument();
    expect(await screen.findByText("Groceries")).toBeInTheDocument();
  });

  it("shows the unlabeled slice in grey", async () => {
    const unlabeledDashboard = {
      ...dashboard,
      categories: [
        ...dashboard.categories,
        {
          label_id: null,
          label_name: "Unlabeled",
          spend_minor: 1200,
          transaction_count: 2,
          monthly_budget_minor: null,
          remaining_minor: null,
          over_budget: false,
          over_budget_by_minor: 0,
          share_pct: 3,
        },
      ],
    };
    const fetchMock = vi.fn((input: RequestInfo | URL) => {
      const url = String(input);
      if (url.includes("/api/v1/accounts")) {
        return json({ accounts });
      }
      if (url.includes("/api/v1/dashboard/months")) {
        return json({ months: ["2026-10", "2026-09"] });
      }
      if (url.includes("/api/v1/dashboard")) {
        return json(unlabeledDashboard);
      }
      if (url.includes("/api/v1/plaid/items")) {
        return json({ items: [] });
      }
      if (url.includes("/api/v1/imports")) {
        return json({ imports: [] });
      }
      return json({ error: { code: "not_found", message: "not found" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    renderDashboard("/u/1/dashboard?month=2026-10");

    const slice = await screen.findByRole("button", {
      name: /^Unlabeled:/,
    });
    expect(slice).toHaveAttribute("stroke", "var(--chart-unlabeled)");
  });

  it("uses the default month from the API response", async () => {
    const fetchMock = vi.fn((input: RequestInfo | URL) => {
      const url = String(input);
      if (url.includes("/api/v1/accounts")) {
        return json({ accounts });
      }
      if (url.includes("/api/v1/dashboard/months")) {
        return json({ months: ["2026-10", "2026-09"] });
      }
      if (url.includes("/api/v1/dashboard")) {
        return json(dashboard);
      }
      if (url.includes("/api/v1/plaid/items")) {
        return json({ items: [] });
      }
      if (url.includes("/api/v1/imports")) {
        return json({ imports: [] });
      }
      if (url.includes("/api/v1/transactions")) {
        return json({
          transactions: [],
          total_count: 0,
          included_count: 0,
          total_minor: 0,
          limit: 200,
          offset: 0,
        });
      }
      return json({ error: { code: "not_found", message: "not found" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    renderDashboard("/u/1/dashboard");

    expect(await screen.findByText("Overview")).toBeInTheDocument();
    expect(
      await screen.findByText("October 2026", { selector: ".period-range" }),
    ).toBeInTheDocument();
    expect(screen.getByText("985.01")).toBeInTheDocument();
    expect(screen.getByText("Groceries")).toBeInTheDocument();
    expect(screen.getByText("760.90")).toBeInTheDocument();
    expect(screen.getByText("of 600.00 · 127%")).toBeInTheDocument();
    expect(screen.getByText("300.00 budget · 44.25 over")).toBeInTheDocument();
    expect(screen.getByText("no change vs Sep")).toBeInTheDocument();

    fireEvent.click(screen.getByText("Groceries"));

    expect(
      await screen.findByRole("region", { name: "Groceries breakdown" }),
    ).toBeInTheDocument();
    const transactionCall = fetchMock.mock.calls
      .map((call) => String(call[0]))
      .find((url) => url.includes("/api/v1/transactions"));
    expect(transactionCall).toContain("label_id=1");
    expect(transactionCall).toContain("from=2026-10-01");
    expect(transactionCall).toContain("to=2026-10-31");
    expect(transactionCall).toContain("excluded=false");
  });

  it("opens a breakdown transaction in the card view", async () => {
    const tx = {
      id: 11,
      account_id: 1,
      account_name: "Amex",
      external_id: null,
      posted_on: "2026-10-28",
      transacted_on: null,
      amount_minor: -11088,
      currency: "CAD",
      payee: "Corner Store",
      memo: "Weekly shop",
      label_id: 1,
      label_name: "Groceries",
      excluded: false,
      deleted_at: null,
      source: "csv",
      pending: false,
      needs_review: false,
      review_reason: "",
      original_amount_minor: null,
      original_currency: "",
      fx_rate: "",
      deleted_by: "",
      source_import_id: 1,
      source_file_name: "activity.csv",
      created_at: "2026-10-28T00:00:00Z",
      updated_at: "2026-10-28T00:00:00Z",
    };
    const fetchMock = vi.fn((input: RequestInfo | URL) => {
      const url = String(input);
      if (url.includes("/api/v1/accounts")) {
        return json({ accounts });
      }
      if (url.includes("/api/v1/labels")) {
        return json({
          labels: [
            {
              id: 1,
              user_id: 1,
              name: "Groceries",
              kind: "out",
              created_at: "2026-01-01T00:00:00Z",
              transaction_count: 14,
            },
          ],
        });
      }
      if (url.includes("/api/v1/dashboard/months")) {
        return json({ months: ["2026-10"] });
      }
      if (url.includes("/api/v1/dashboard")) {
        return json(dashboard);
      }
      if (url.includes("/api/v1/plaid/items")) {
        return json({ items: [] });
      }
      if (url.includes("/api/v1/imports")) {
        return json({ imports: [] });
      }
      if (url.includes("/api/v1/transactions")) {
        return json({
          transactions: [tx],
          total_count: 1,
          included_count: 1,
          total_minor: -11088,
          limit: 200,
          offset: 0,
        });
      }
      return json({ error: { code: "not_found", message: "not found" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    renderDashboard("/u/1/dashboard?month=2026-10");

    fireEvent.click(await screen.findByText("Groceries"));
    const breakdown = await screen.findByRole("region", {
      name: "Groceries breakdown",
    });
    fireEvent.click(
      within(breakdown).getByRole("button", { name: "Open Corner Store" }),
    );
    expect(
      await screen.findByRole("dialog", { name: "Transaction: Corner Store" }),
    ).toBeInTheDocument();
  });

  it("sends the selected account to the dashboard query", async () => {
    const fetchMock = vi.fn((input: RequestInfo | URL) => {
      const url = String(input);
      if (url.includes("/api/v1/accounts")) {
        return json({ accounts });
      }
      if (url.includes("/api/v1/dashboard/months")) {
        return json({ months: ["2026-10", "2026-09"] });
      }
      if (url.includes("/api/v1/dashboard")) {
        return json(dashboard);
      }
      if (url.includes("/api/v1/plaid/items")) {
        return json({ items: [] });
      }
      if (url.includes("/api/v1/imports")) {
        return json({ imports: [] });
      }
      return json({ error: { code: "not_found", message: "not found" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    renderDashboard("/u/1/dashboard?month=2026-10&account_id=1");

    expect(
      await screen.findByText("October 2026", { selector: ".period-range" }),
    ).toBeInTheDocument();

    const dashboardCalls = fetchMock.mock.calls
      .map((call) => String(call[0]))
      .filter((url) => url.includes("/api/v1/dashboard"));
    expect(dashboardCalls.some((url) => url.includes("account_id=1"))).toBe(
      true,
    );
  });

  it("shows the money in page and its filtered breakdown", async () => {
    const fetchMock = vi.fn((input: RequestInfo | URL) => {
      const url = String(input);
      if (url.includes("/api/v1/accounts")) {
        return json({ accounts });
      }
      if (url.includes("/api/v1/dashboard/months")) {
        return json({ months: ["2026-10", "2026-09"] });
      }
      if (url.includes("/api/v1/dashboard")) {
        return json(dashboard);
      }
      if (url.includes("/api/v1/plaid/items")) {
        return json({ items: [] });
      }
      if (url.includes("/api/v1/imports")) {
        return json({ imports: [] });
      }
      if (url.includes("/api/v1/transactions")) {
        return json({
          transactions: [],
          total_count: 0,
          included_count: 0,
          total_minor: 0,
          limit: 200,
          offset: 0,
        });
      }
      return json({ error: { code: "not_found", message: "not found" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    renderDashboard("/u/1/dashboard?month=2026-10");

    expect(await screen.findByText("Groceries")).toBeInTheDocument();
    expect(screen.queryByText("Salary")).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("tab", { name: "Money in" }));

    expect(await screen.findByText("Money in by label")).toBeInTheDocument();
    expect(screen.getByText("Salary")).toBeInTheDocument();
    fireEvent.click(screen.getByText("Salary"));

    expect(
      await screen.findByRole("region", { name: "Salary breakdown" }),
    ).toBeInTheDocument();
    const transactionCall = fetchMock.mock.calls
      .map((call) => String(call[0]))
      .find((url) => url.includes("/api/v1/transactions"));
    expect(transactionCall).toContain("direction=in");
    expect(transactionCall).toContain("label_id=4");
  });

  it("moves between chart pages with the arrows", async () => {
    const fetchMock = vi.fn((input: RequestInfo | URL) => {
      const url = String(input);
      if (url.includes("/api/v1/accounts")) {
        return json({ accounts });
      }
      if (url.includes("/api/v1/dashboard/months")) {
        return json({ months: ["2026-10"] });
      }
      if (url.includes("/api/v1/dashboard")) {
        return json(dashboard);
      }
      if (url.includes("/api/v1/plaid/items")) {
        return json({ items: [] });
      }
      if (url.includes("/api/v1/imports")) {
        return json({ imports: [] });
      }
      return json({ error: { code: "not_found", message: "not found" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    renderDashboard("/u/1/dashboard?month=2026-10");

    expect(await screen.findByText("Net spend by label")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Next page" }));
    expect(await screen.findByText("Money in by label")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Previous page" }));
    expect(await screen.findByText("Net spend by label")).toBeInTheDocument();
  });

  it("requests a new month when the month changes", async () => {
    const fetchMock = vi.fn((input: RequestInfo | URL) => {
      const url = String(input);
      if (url.includes("/api/v1/accounts")) {
        return json({ accounts });
      }
      if (url.includes("/api/v1/dashboard/months")) {
        return json({ months: ["2026-10", "2026-09"] });
      }
      if (url.includes("/api/v1/dashboard")) {
        return json(dashboard);
      }
      if (url.includes("/api/v1/plaid/items")) {
        return json({ items: [] });
      }
      if (url.includes("/api/v1/imports")) {
        return json({ imports: [] });
      }
      return json({ error: { code: "not_found", message: "not found" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    renderDashboard("/u/1/dashboard?month=2026-10");

    const monthInput = await screen.findByRole("combobox", { name: "Month" });
    fireEvent.change(monthInput, { target: { value: "2026-09" } });

    await waitFor(() => {
      const dashboardCalls = fetchMock.mock.calls
        .map((call) => String(call[0]))
        .filter((url) => url.includes("/api/v1/dashboard"));
      expect(dashboardCalls.some((url) => url.includes("month=2026-09"))).toBe(
        true,
      );
    });
  });
});
