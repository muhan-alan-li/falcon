import { afterEach, describe, expect, it, vi } from "vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { ConnectionsPage } from "./ConnectionsPage";

function json(body: unknown, status = 200): Promise<Response> {
  return Promise.resolve(
    new Response(JSON.stringify(body), {
      status,
      headers: { "Content-Type": "application/json" },
    }),
  );
}

const item = {
  id: 3,
  institution_name: "Wealthsimple",
  status: "active",
  last_synced_at: "2026-11-20T20:00:00Z",
  last_checked_at: "2026-11-21T20:00:00Z",
  last_failed_update: null,
  initial_update_complete: true,
  historical_update_complete: true,
  last_error: "",
  sync: null,
  accounts: [
    {
      plaid_account_id: "acc-1",
      account_id: 11,
      name: "Chequing",
      official_name: "Wealthsimple Chequing",
      mask: "1234",
      type: "depository",
      subtype: "checking",
      currency: "CAD",
      supported: true,
      unsupported_reason: "",
      import_from: "2026-08-22",
      mapped: true,
    },
    {
      plaid_account_id: "acc-2",
      account_id: null,
      name: "Trade",
      official_name: "Wealthsimple Trade",
      mask: "5678",
      type: "investment",
      subtype: "investment",
      currency: "CAD",
      supported: false,
      unsupported_reason: "Investment accounts are not supported.",
      import_from: null,
      mapped: false,
    },
  ],
};

function renderPage() {
  return render(
    <MemoryRouter initialEntries={["/u/1/connections"]}>
      <Routes>
        <Route path="/u/:userId/connections" element={<ConnectionsPage />} />
      </Routes>
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("ConnectionsPage", () => {
  it("uses short status labels for connection accounts", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn((input: RequestInfo | URL) => {
        if (String(input).includes("/api/v1/plaid/items")) {
          return json({ items: [item] });
        }
        return json({ error: { code: "not_found", message: "not found" } });
      }),
    );

    renderPage();

    expect(
      await screen.findByRole("img", { name: "Healthy" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("img", { name: "Unsupported" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("columnheader", { name: "Status" }),
    ).not.toBeInTheDocument();
    expect(await screen.findByText("Manual accounts")).toBeInTheDocument();

    const panel = document.querySelector("details.accounts-panel");
    const grid = document.querySelector(".setup-grid");
    expect(panel).not.toBeNull();
    expect(grid).not.toBeNull();
    expect(
      panel!.compareDocumentPosition(grid!) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("creates a manual account from the page header", async () => {
    const created = {
      id: 9,
      user_id: 1,
      name: "Wallet",
      type: "chequing",
      currency: "CAD",
      format: "",
      plaid_linked: false,
      created_at: "2026-11-23T20:00:00Z",
    };
    const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.includes("/api/v1/accounts") && init?.method === "POST") {
        return json(created, 201);
      }
      if (url.includes("/api/v1/plaid/items")) {
        return json({ items: [] });
      }
      return json({ error: { code: "not_found", message: "not found" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    renderPage();

    fireEvent.click(await screen.findByRole("button", { name: "New account" }));
    expect(
      await screen.findByRole("dialog", { name: "New account" }),
    ).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText("Account name"), {
      target: { value: "Wallet" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Create account" }));

    expect(
      await screen.findByText(
        "Account created. You can add transactions to it.",
      ),
    ).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/v1/accounts",
      expect.objectContaining({ method: "POST" }),
    );
  });

  it("renames a mapped account from an edit card", async () => {
    const fetchMock = vi.fn((input: RequestInfo | URL, _init?: RequestInit) => {
      const url = String(input);
      if (url.includes("/api/v1/plaid/items")) {
        return json({ items: [item] });
      }
      if (url.includes("/api/v1/accounts/11")) {
        return json({ ...item.accounts[0], name: "Everyday" });
      }
      return json({ error: { code: "not_found", message: "not found" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    renderPage();

    fireEvent.click(await screen.findByRole("button", { name: "Chequing" }));
    expect(
      await screen.findByRole("dialog", { name: "Account: Chequing" }),
    ).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText("Account name"), {
      target: { value: "Everyday" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save account" }));

    await waitFor(() =>
      expect(fetchMock).toHaveBeenCalledWith(
        expect.stringContaining("/api/v1/accounts/11"),
        expect.objectContaining({ method: "PATCH" }),
      ),
    );
  });
});
