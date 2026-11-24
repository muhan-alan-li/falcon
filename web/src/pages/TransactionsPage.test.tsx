import { afterEach, describe, expect, it, vi } from "vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { TransactionsPage } from "./TransactionsPage";
import { SessionProvider } from "../hooks/useSession";

function json(body: unknown): Promise<Response> {
  return Promise.resolve(
    new Response(JSON.stringify(body), {
      status: 200,
      headers: { "Content-Type": "application/json" },
    }),
  );
}

const account = {
  id: 1,
  user_id: 1,
  name: "Amex",
  type: "credit_card",
  currency: "CAD",
  format: "amex_ca",
  plaid_linked: false,
  created_at: "2026-11-12T20:00:00Z",
};

const label = {
  id: 1,
  user_id: 1,
  name: "Food",
  created_at: "2026-11-12T20:00:00Z",
  transaction_count: 1,
};

const transaction = {
  id: 7,
  account_id: 1,
  account_name: "Amex",
  external_id: null,
  posted_on: "2026-10-28",
  transacted_on: null,
  amount_minor: -1234,
  currency: "CAD",
  payee: "EXAMPLE COFFEE SHOP",
  memo: "Lunch",
  label_id: 1,
  label_name: "Food",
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
  created_at: "2026-11-12T20:00:00Z",
  updated_at: "2026-11-12T20:00:00Z",
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("TransactionsPage", () => {
  it("renders a transaction from the API", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn((input: RequestInfo | URL) => {
        const url = String(input);
        if (url.includes("/api/v1/accounts")) {
          return json({ accounts: [account] });
        }
        if (url.includes("/api/v1/labels")) {
          return json({ labels: [label] });
        }
        if (url.includes("/api/v1/transactions")) {
          return json({
            transactions: [transaction],
            total_count: 1,
            included_count: 1,
            total_minor: -1234,
            limit: 20,
            offset: 0,
          });
        }
        return json({ error: { code: "not_found", message: "not found" } });
      }),
    );

    render(
      <MemoryRouter initialEntries={["/u/1/transactions"]}>
        <Routes>
          <Route
            path="/u/:userId/transactions"
            element={<TransactionsPage />}
          />
        </Routes>
      </MemoryRouter>,
    );

    expect(await screen.findByText("EXAMPLE COFFEE SHOP")).toBeInTheDocument();
    expect(screen.getByText("Lunch")).toBeInTheDocument();
    expect(screen.getByText("-12.34")).toBeInTheDocument();
    expect(screen.getByText("Showing 1 of 1 transactions")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Select" })).toBeInTheDocument();
  });

  it("shows a pending chip and a review row", async () => {
    const pendingReview = {
      ...transaction,
      id: 8,
      payee: "FOREIGN PURCHASE",
      source: "plaid",
      pending: true,
      needs_review: true,
      review_reason: "Set the CAD amount.",
      original_amount_minor: -1000,
      original_currency: "USD",
    };

    const fetchMock = vi.fn((input: RequestInfo | URL) => {
      const url = String(input);
      if (url.includes("/api/v1/accounts")) {
        return json({ accounts: [account] });
      }
      if (url.includes("/api/v1/labels")) {
        return json({ labels: [label] });
      }
      if (url.endsWith("/api/v1/plaid/transactions/8/resolve")) {
        return json({
          ...pendingReview,
          needs_review: false,
          amount_minor: -1360,
        });
      }
      if (url.includes("/api/v1/transactions")) {
        return json({
          transactions: [pendingReview],
          total_count: 1,
          included_count: 0,
          total_minor: 0,
          limit: 20,
          offset: 0,
        });
      }
      return json({ error: { code: "not_found", message: "not found" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    render(
      <MemoryRouter initialEntries={["/u/1/transactions"]}>
        <Routes>
          <Route
            path="/u/:userId/transactions"
            element={<TransactionsPage />}
          />
        </Routes>
      </MemoryRouter>,
    );

    expect(
      await screen.findByText("Pending", { selector: ".chip" }),
    ).toBeInTheDocument();
    expect(screen.queryByText("Bank sync")).not.toBeInTheDocument();
    expect(screen.getByText("Set the CAD amount.")).toBeInTheDocument();
    expect(screen.getByText(/Original: -10.00 USD/)).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("CAD amount for FOREIGN PURCHASE"), {
      target: { value: "-13.60" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Resolve" }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith(
        "/api/v1/plaid/transactions/8/resolve",
        expect.objectContaining({ method: "POST" }),
      );
    });
  });

  it("shows another user in view-only mode", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn((input: RequestInfo | URL) => {
        const url = String(input);
        if (url.includes("/api/v1/accounts")) {
          return json({ accounts: [account] });
        }
        if (url.includes("/api/v1/labels")) {
          return json({ labels: [label] });
        }
        if (url.includes("/api/v1/transactions")) {
          return json({
            transactions: [transaction],
            total_count: 1,
            included_count: 1,
            total_minor: -1234,
            limit: 20,
            offset: 0,
          });
        }
        return json({ error: { code: "not_found", message: "not found" } });
      }),
    );

    render(
      <MemoryRouter initialEntries={["/u/2/transactions"]}>
        <SessionProvider
          session={{
            user: { id: 1, name: "Alex", email: "alex@example.com" },
            users: [
              { id: 1, name: "Alex", email: "alex@example.com" },
              { id: 2, name: "Sam", email: "sam@example.com" },
            ],
            plaid_enabled: true,
            connections_enabled: true,
            classify_enabled: false,
          }}
        >
          <Routes>
            <Route
              path="/u/:userId/transactions"
              element={<TransactionsPage />}
            />
          </Routes>
        </SessionProvider>
      </MemoryRouter>,
    );

    expect(await screen.findByText("View only.")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "New transaction" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Select" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Edit" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Delete" }),
    ).not.toBeInTheDocument();
  });

  it("opens a transaction in a side pane instead of a new page", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn((input: RequestInfo | URL) => {
        const url = String(input);
        if (url.includes("/api/v1/accounts")) {
          return json({ accounts: [account] });
        }
        if (url.includes("/api/v1/labels")) {
          return json({ labels: [label] });
        }
        if (url.includes("/api/v1/transactions")) {
          return json({
            transactions: [transaction],
            total_count: 1,
            included_count: 1,
            total_minor: -1234,
            limit: 20,
            offset: 0,
          });
        }
        return json({ error: { code: "not_found", message: "not found" } });
      }),
    );

    render(
      <MemoryRouter initialEntries={["/u/1/transactions"]}>
        <Routes>
          <Route
            path="/u/:userId/transactions"
            element={<TransactionsPage />}
          />
          <Route
            path="/u/:userId/transactions/:id/edit"
            element={<p>Edit page</p>}
          />
        </Routes>
      </MemoryRouter>,
    );

    expect(await screen.findByText("EXAMPLE COFFEE SHOP")).toBeInTheDocument();
    fireEvent.click(
      screen.getByRole("button", { name: "Open EXAMPLE COFFEE SHOP" }),
    );

    const pane = await screen.findByRole("dialog", {
      name: /Transaction: EXAMPLE COFFEE SHOP/,
    });
    expect(pane).toBeInTheDocument();
    expect(screen.getByLabelText("Payee")).toHaveValue("EXAMPLE COFFEE SHOP");
    expect(screen.queryByText("Edit page")).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Close" }));
    expect(
      screen.queryByRole("dialog", {
        name: /Transaction: EXAMPLE COFFEE SHOP/,
      }),
    ).not.toBeInTheDocument();
  });

  it("generates a label from the transaction card", async () => {
    const unlabeled = {
      ...transaction,
      id: 9,
      label_id: null,
      label_name: null,
    };
    const fetchMock = vi.fn((input: RequestInfo | URL) => {
      const url = String(input);
      if (url.endsWith("/api/v1/transactions/generate-labels")) {
        return json({ queued: 1 });
      }
      if (url.includes("/api/v1/accounts")) {
        return json({ accounts: [account] });
      }
      if (url.includes("/api/v1/labels")) {
        return json({ labels: [label] });
      }
      if (url.includes("/api/v1/transactions")) {
        return json({
          transactions: [unlabeled],
          total_count: 1,
          included_count: 1,
          total_minor: -1234,
          limit: 20,
          offset: 0,
        });
      }
      return json({ error: { code: "not_found", message: "not found" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    render(
      <MemoryRouter initialEntries={["/u/1/transactions"]}>
        <SessionProvider
          session={{
            user: { id: 1, name: "Alex", email: "alex@example.com" },
            users: [{ id: 1, name: "Alex", email: "alex@example.com" }],
            plaid_enabled: false,
            connections_enabled: false,
            classify_enabled: true,
          }}
        >
          <Routes>
            <Route
              path="/u/:userId/transactions"
              element={<TransactionsPage />}
            />
          </Routes>
        </SessionProvider>
      </MemoryRouter>,
    );

    fireEvent.click(
      await screen.findByRole("button", { name: "Open EXAMPLE COFFEE SHOP" }),
    );
    fireEvent.click(
      await screen.findByRole("button", { name: "Generate label" }),
    );

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith(
        "/api/v1/transactions/generate-labels",
        expect.objectContaining({
          method: "POST",
          body: JSON.stringify({ ids: [9] }),
        }),
      );
    });
    expect(
      await screen.findByText("Label generation queued."),
    ).toBeInTheDocument();
  });

  it("queues label generation for selected transactions", async () => {
    const fetchMock = vi.fn((input: RequestInfo | URL) => {
      const url = String(input);
      if (url.endsWith("/api/v1/transactions/generate-labels")) {
        return json({ queued: 1 });
      }
      if (url.includes("/api/v1/accounts")) {
        return json({ accounts: [account] });
      }
      if (url.includes("/api/v1/labels")) {
        return json({ labels: [label] });
      }
      if (url.includes("/api/v1/transactions")) {
        return json({
          transactions: [transaction],
          total_count: 1,
          included_count: 1,
          total_minor: -1234,
          limit: 20,
          offset: 0,
        });
      }
      return json({ error: { code: "not_found", message: "not found" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    render(
      <MemoryRouter initialEntries={["/u/1/transactions"]}>
        <Routes>
          <Route
            path="/u/:userId/transactions"
            element={<TransactionsPage />}
          />
        </Routes>
      </MemoryRouter>,
    );

    expect(await screen.findByText("EXAMPLE COFFEE SHOP")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Select" }));
    const checkbox = await screen.findByLabelText<HTMLInputElement>(
      "Select EXAMPLE COFFEE SHOP",
    );
    await waitFor(() => {
      if (!checkbox.checked) {
        fireEvent.click(checkbox);
      }
      expect(
        screen.getByRole("button", { name: "Generate labels" }),
      ).toBeEnabled();
    });
    fireEvent.click(screen.getByRole("button", { name: "Generate labels" }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith(
        "/api/v1/transactions/generate-labels",
        expect.objectContaining({
          method: "POST",
          body: JSON.stringify({ ids: [7] }),
        }),
      );
    });
    expect(
      await screen.findByText("Label generation queued."),
    ).toBeInTheDocument();
  });

  it("opens a new transaction card instead of a new page", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn((input: RequestInfo | URL) => {
        const url = String(input);
        if (url.includes("/api/v1/accounts")) {
          return json({ accounts: [account] });
        }
        if (url.includes("/api/v1/labels")) {
          return json({ labels: [label] });
        }
        if (url.includes("/api/v1/transactions")) {
          return json({
            transactions: [transaction],
            total_count: 1,
            included_count: 1,
            total_minor: -1234,
            limit: 20,
            offset: 0,
          });
        }
        return json({ error: { code: "not_found", message: "not found" } });
      }),
    );

    render(
      <MemoryRouter initialEntries={["/u/1/transactions"]}>
        <Routes>
          <Route
            path="/u/:userId/transactions"
            element={<TransactionsPage />}
          />
          <Route path="/u/:userId/transactions/new" element={<p>New page</p>} />
        </Routes>
      </MemoryRouter>,
    );

    expect(await screen.findByText("EXAMPLE COFFEE SHOP")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "New transaction" }));

    expect(
      await screen.findByRole("dialog", { name: "New transaction" }),
    ).toBeInTheDocument();
    expect(screen.getByLabelText("Payee")).toHaveValue("");
    expect(screen.queryByText("New page")).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Close" }));
    expect(
      screen.queryByRole("dialog", { name: "New transaction" }),
    ).not.toBeInTheDocument();
  });
});
