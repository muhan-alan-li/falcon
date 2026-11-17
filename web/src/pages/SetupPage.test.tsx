import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { SetupPage } from "./SetupPage";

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
  transaction_count: 3,
};

const budget = {
  label_id: 1,
  amount_minor: 15000,
  updated_at: "2026-11-12T20:00:00Z",
};

function renderSetup() {
  return render(
    <MemoryRouter initialEntries={["/s/1/setup"]}>
      <Routes>
        <Route path="/s/:spaceId/setup" element={<SetupPage />} />
      </Routes>
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("SetupPage", () => {
  it("renders one account and one label from stubbed API responses", async () => {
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
        if (url.includes("/api/v1/budgets")) {
          return json({ budgets: [budget] });
        }
        return json({ error: { code: "not_found", message: "not found" } });
      }),
    );

    renderSetup();

    expect(await screen.findByText("Amex")).toBeInTheDocument();
    expect(screen.getAllByText("Credit card").length).toBeGreaterThan(0);
    expect(screen.getByText("CAD")).toBeInTheDocument();
    expect(screen.getByDisplayValue("Food")).toBeInTheDocument();
    expect(await screen.findByDisplayValue("150.00")).toBeInTheDocument();
  });

  it("sends a DELETE request for a blank budget input when the user saves", async () => {
    const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.includes("/api/v1/accounts")) {
        return json({ accounts: [account] });
      }
      if (url.includes("/api/v1/labels")) {
        return json({ labels: [label] });
      }
      if (url.includes("/api/v1/budgets") && (!init || init.method === undefined)) {
        return json({ budgets: [budget] });
      }
      if (url.endsWith("/api/v1/budgets/1") && init?.method === "DELETE") {
        return Promise.resolve(new Response(null, { status: 204 }));
      }
      return json({ error: { code: "not_found", message: "not found" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    renderSetup();

    const input = await screen.findByLabelText("Monthly budget for Food");
    fireEvent.change(input, { target: { value: "" } });
    fireEvent.click(screen.getByRole("button", { name: "Save budgets" }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith(
        "/api/v1/budgets/1",
        expect.objectContaining({ method: "DELETE" }),
      );
    });
  });

  it("sends a PUT request with the parsed minor amount for a non-blank budget input", async () => {
    const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.includes("/api/v1/accounts")) {
        return json({ accounts: [account] });
      }
      if (url.includes("/api/v1/labels")) {
        return json({ labels: [label] });
      }
      if (url.includes("/api/v1/budgets") && (!init || init.method === undefined)) {
        return json({ budgets: [] });
      }
      if (url.endsWith("/api/v1/budgets/1") && init?.method === "PUT") {
        return json({ label_id: 1, amount_minor: 20050, updated_at: "2026-11-12T20:00:00Z" });
      }
      return json({ error: { code: "not_found", message: "not found" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    renderSetup();

    const input = await screen.findByLabelText("Monthly budget for Food");
    fireEvent.change(input, { target: { value: "200.50" } });
    fireEvent.click(screen.getByRole("button", { name: "Save budgets" }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith(
        "/api/v1/budgets/1",
        expect.objectContaining({
          method: "PUT",
          body: JSON.stringify({ amount_minor: 20050 }),
        }),
      );
    });
  });

  it("keeps an unsaved budget value when the labels reload", async () => {
    let labelCalls = 0;
    const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.includes("/api/v1/accounts")) {
        return json({ accounts: [account] });
      }
      if (url.includes("/api/v1/labels") && init?.method === undefined) {
        labelCalls += 1;
        return json({ labels: [label] });
      }
      if (url.includes("/api/v1/budgets") && init?.method === undefined) {
        return json({ budgets: [budget] });
      }
      if (url.endsWith("/api/v1/labels/1") && init?.method === "PATCH") {
        return json(label);
      }
      return json({ error: { code: "not_found", message: "not found" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    renderSetup();

    const input = await screen.findByDisplayValue("150.00");
    fireEvent.change(input, { target: { value: "175.00" } });
    const renameButton = screen.getAllByRole("button", { name: "Save" })[0];
    expect(renameButton).toBeDefined();
    if (renameButton) {
      fireEvent.click(renameButton);
    }

    await waitFor(() => {
      expect(labelCalls).toBeGreaterThan(1);
    });
    expect(screen.getByLabelText("Monthly budget for Food")).toHaveValue("175.00");
  });
});
