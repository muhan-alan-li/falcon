import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { TransactionsPage } from "./TransactionsPage";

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
  name: "Amex",
  type: "credit_card",
  currency: "CAD",
  created_at: "2026-11-12T20:00:00Z",
};

const label = {
  id: 1,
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
      <MemoryRouter initialEntries={["/s/1/transactions"]}>
        <Routes>
          <Route path="/s/:spaceId/transactions" element={<TransactionsPage />} />
        </Routes>
      </MemoryRouter>,
    );

    expect(await screen.findByText("EXAMPLE COFFEE SHOP")).toBeInTheDocument();
    expect(screen.getByText("Lunch")).toBeInTheDocument();
    expect(screen.getByText("-12.34")).toBeInTheDocument();
    expect(screen.getByText("Showing 1 of 1 transactions")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Select" })).toBeInTheDocument();
  });
});
