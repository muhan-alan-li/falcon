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
import { ReviewPage } from "./ReviewPage";

function json(body: unknown): Promise<Response> {
  return Promise.resolve(
    new Response(JSON.stringify(body), {
      status: 200,
      headers: { "Content-Type": "application/json" },
    }),
  );
}

const label = {
  id: 1,
  user_id: 1,
  name: "Food",
  created_at: "2026-11-12T20:00:00Z",
  transaction_count: 3,
};

const first = {
  id: 11,
  account_id: 3,
  account_name: "Amex",
  external_id: null,
  posted_on: "2026-10-02",
  transacted_on: null,
  amount_minor: -1250,
  currency: "CAD",
  payee: "Coffee",
  memo: "",
  label_id: null,
  label_name: null,
  excluded: false,
  deleted_at: null,
  source: "plaid",
  pending: false,
  reviewed: false,
  needs_review: false,
  review_reason: "",
  original_amount_minor: null,
  original_currency: "",
  fx_rate: "",
  deleted_by: "",
  source_import_id: null,
  source_file_name: null,
  created_at: "2026-11-18T19:00:00Z",
  updated_at: "2026-11-18T19:00:00Z",
};

const second = {
  ...first,
  id: 12,
  posted_on: "2026-10-03",
  amount_minor: -2200,
  payee: "Lunch",
};

function renderReview() {
  return render(
    <MemoryRouter initialEntries={["/u/1/review"]}>
      <Routes>
        <Route path="/u/:userId/review" element={<ReviewPage />} />
      </Routes>
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("ReviewPage", () => {
  it("edits the name and label, then marks the card reviewed", async () => {
    let patched: unknown = null;
    const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.includes("/api/v1/labels")) {
        return json({ labels: [label] });
      }
      if (url.includes("/api/v1/budgets")) {
        return json({ budgets: [] });
      }
      if (url.includes("/api/v1/transactions?") && init?.method === undefined) {
        return json({
          transactions: [first, second],
          total_count: 2,
          included_count: 2,
          total_minor: -3450,
          limit: 500,
          offset: 0,
        });
      }
      if (url.endsWith("/api/v1/transactions/11") && init?.method === "PATCH") {
        patched = JSON.parse(String(init.body));
        return json({
          ...first,
          payee: "Coffee Shop",
          label_id: 1,
          label_name: "Food",
          reviewed: true,
        });
      }
      return json({ error: { code: "not_found", message: "not found" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    renderReview();

    expect(await screen.findByDisplayValue("Coffee")).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText("Name"), {
      target: { value: "Coffee Shop" },
    });
    fireEvent.change(screen.getByLabelText("Label"), {
      target: { value: "1" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Mark reviewed" }));

    await waitFor(() => {
      expect(patched).toEqual({
        payee: "Coffee Shop",
        label_id: 1,
        reviewed: true,
      });
    });
    expect(await screen.findByDisplayValue("Lunch")).toBeInTheDocument();
  });

  it("excludes the card and moves to the next transaction", async () => {
    let patched: unknown = null;
    vi.stubGlobal(
      "fetch",
      vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
        const url = String(input);
        if (url.includes("/api/v1/labels")) {
          return json({ labels: [] });
        }
        if (url.includes("/api/v1/budgets")) {
          return json({ budgets: [] });
        }
        if (
          url.includes("/api/v1/transactions?") &&
          init?.method === undefined
        ) {
          return json({
            transactions: [first, second],
            total_count: 2,
            included_count: 2,
            total_minor: -3450,
            limit: 0,
            offset: 0,
          });
        }
        if (
          url.endsWith("/api/v1/transactions/11") &&
          init?.method === "PATCH"
        ) {
          patched = JSON.parse(String(init.body));
          return json({ ...first, excluded: true, reviewed: true });
        }
        return json({ error: { code: "not_found", message: "not found" } });
      }),
    );

    renderReview();

    expect(await screen.findByDisplayValue("Coffee")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Exclude" }));

    await waitFor(() => {
      expect(patched).toEqual({
        excluded: true,
        reviewed: true,
      });
    });
    expect(await screen.findByDisplayValue("Lunch")).toBeInTheDocument();
  });

  it("offers only money in labels for an income card", async () => {
    let patched: unknown = null;
    const income = { ...first, id: 13, amount_minor: 5000, payee: "Paycheck" };
    vi.stubGlobal(
      "fetch",
      vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
        const url = String(input);
        if (url.includes("/api/v1/labels")) {
          return json({
            labels: [
              { ...label, id: 1, name: "Food", kind: "out" },
              {
                id: 2,
                user_id: 1,
                name: "Salary",
                kind: "in",
                created_at: "2026-11-12T20:00:00Z",
              },
            ],
          });
        }
        if (url.includes("/api/v1/budgets")) {
          return json({ budgets: [] });
        }
        if (
          url.includes("/api/v1/transactions?") &&
          init?.method === undefined
        ) {
          return json({
            transactions: [income],
            total_count: 1,
            included_count: 1,
            total_minor: 5000,
            limit: 0,
            offset: 0,
          });
        }
        if (
          url.endsWith("/api/v1/transactions/13") &&
          init?.method === "PATCH"
        ) {
          patched = JSON.parse(String(init.body));
          return json({ ...income, reviewed: true, label_id: 2 });
        }
        return json({ error: { code: "not_found", message: "not found" } });
      }),
    );

    renderReview();

    const select = await screen.findByLabelText("Label");
    expect(within(select).queryByRole("option", { name: "Food" })).toBeNull();
    expect(
      within(select).getByRole("option", { name: "Salary" }),
    ).toBeInTheDocument();
    fireEvent.change(select, { target: { value: "2" } });
    fireEvent.click(screen.getByRole("button", { name: "Mark reviewed" }));

    await waitFor(() => {
      expect(patched).toEqual({
        payee: "Paycheck",
        label_id: 2,
        reviewed: true,
      });
    });
  });

  it("skips a card without a PATCH and returns to it later", async () => {
    let patchCount = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
        const url = String(input);
        if (url.includes("/api/v1/labels")) {
          return json({ labels: [] });
        }
        if (url.includes("/api/v1/budgets")) {
          return json({ budgets: [] });
        }
        if (
          url.includes("/api/v1/transactions?") &&
          init?.method === undefined
        ) {
          return json({
            transactions: [first, second],
            total_count: 2,
            included_count: 2,
            total_minor: -3450,
            limit: 500,
            offset: 0,
          });
        }
        if (init?.method === "PATCH") {
          patchCount += 1;
          return json({ ...first, reviewed: true });
        }
        return json({ error: { code: "not_found", message: "not found" } });
      }),
    );

    renderReview();

    expect(await screen.findByDisplayValue("Coffee")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Skip" }));

    expect(await screen.findByDisplayValue("Lunch")).toBeInTheDocument();
    expect(patchCount).toBe(0);

    fireEvent.click(screen.getByRole("button", { name: "Skip" }));

    expect(await screen.findByDisplayValue("Coffee")).toBeInTheDocument();
    expect(patchCount).toBe(0);
  });
});
