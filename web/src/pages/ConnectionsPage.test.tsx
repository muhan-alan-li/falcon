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

function json(body: unknown): Promise<Response> {
  return Promise.resolve(
    new Response(JSON.stringify(body), {
      status: 200,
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
