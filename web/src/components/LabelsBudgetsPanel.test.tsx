import { afterEach, describe, expect, it, vi } from "vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { LabelsBudgetsPanel } from "./LabelsBudgetsPanel";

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

const budget = {
  label_id: 1,
  amount_minor: 15000,
  updated_at: "2026-11-12T20:00:00Z",
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("LabelsBudgetsPanel", () => {
  it("renders a label with its monthly budget", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn((input: RequestInfo | URL) => {
        const url = String(input);
        if (url.includes("/api/v1/labels")) {
          return json({ labels: [label] });
        }
        if (url.includes("/api/v1/budgets")) {
          return json({ budgets: [budget] });
        }
        return json({ error: { code: "not_found", message: "not found" } });
      }),
    );

    const { container } = render(<LabelsBudgetsPanel userId={1} />);
    expect(container.querySelector("details")?.open).toBe(false);
    fireEvent.click(screen.getByText("Labels and budgets"));

    expect(await screen.findByDisplayValue("Food")).toBeInTheDocument();
    expect(await screen.findByDisplayValue("150.00")).toBeInTheDocument();
  });

  it("deletes a budget when the user saves a blank amount", async () => {
    const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.includes("/api/v1/labels")) {
        return json({ labels: [label] });
      }
      if (
        url.includes("/api/v1/budgets") &&
        (!init || init.method === undefined)
      ) {
        return json({ budgets: [budget] });
      }
      if (url.endsWith("/api/v1/budgets/1") && init?.method === "DELETE") {
        return Promise.resolve(new Response(null, { status: 204 }));
      }
      return json({ error: { code: "not_found", message: "not found" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    render(<LabelsBudgetsPanel userId={1} />);
    fireEvent.click(screen.getByText("Labels and budgets"));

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

  it("saves a parsed monthly budget amount", async () => {
    const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.includes("/api/v1/labels")) {
        return json({ labels: [label] });
      }
      if (
        url.includes("/api/v1/budgets") &&
        (!init || init.method === undefined)
      ) {
        return json({ budgets: [] });
      }
      if (url.endsWith("/api/v1/budgets/1") && init?.method === "PUT") {
        return json({
          label_id: 1,
          amount_minor: 20050,
          updated_at: "2026-11-12T20:00:00Z",
        });
      }
      return json({ error: { code: "not_found", message: "not found" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    render(<LabelsBudgetsPanel userId={1} />);
    fireEvent.click(screen.getByText("Labels and budgets"));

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
});
