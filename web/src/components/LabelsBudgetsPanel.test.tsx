import { afterEach, describe, expect, it, vi } from "vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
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
    expect(screen.getAllByRole("button", { name: "Save" })).toHaveLength(1);
    expect(
      screen.getByRole("button", { name: "Add new label" }),
    ).toBeInTheDocument();
    expect(screen.queryByLabelText("New label name")).not.toBeInTheDocument();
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
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith(
        "/api/v1/budgets/1",
        expect.objectContaining({ method: "DELETE" }),
      );
    });
  });

  it("creates a label from the blank last row", async () => {
    const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.includes("/api/v1/labels") && init?.method === "POST") {
        return json({
          id: 2,
          user_id: 1,
          name: "Travel",
          created_at: "2026-11-12T20:00:00Z",
          transaction_count: 0,
        });
      }
      if (url.includes("/api/v1/labels")) {
        return json({ labels: [label] });
      }
      if (url.includes("/api/v1/budgets")) {
        return json({ budgets: [budget] });
      }
      return json({ error: { code: "not_found", message: "not found" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    render(<LabelsBudgetsPanel userId={1} />);
    fireEvent.click(screen.getByText("Labels and budgets"));

    fireEvent.click(screen.getByRole("button", { name: "Add new label" }));
    const input = await screen.findByLabelText("New label name");
    const rows = screen.getByRole("table").querySelectorAll("tbody tr");
    expect(rows[rows.length - 1]).toContainElement(input);
    expect(input).toHaveValue("");

    fireEvent.change(input, { target: { value: "Travel" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith(
        "/api/v1/labels",
        expect.objectContaining({
          method: "POST",
          body: JSON.stringify({ name: "Travel", user_id: 1, kind: "out" }),
        }),
      );
    });
  });

  it("removes an unsaved row without calling the backend", async () => {
    const fetchMock = vi.fn((input: RequestInfo | URL) => {
      const url = String(input);
      if (url.includes("/api/v1/labels")) {
        return json({ labels: [label] });
      }
      if (url.includes("/api/v1/budgets")) {
        return json({ budgets: [budget] });
      }
      return json({ error: { code: "not_found", message: "not found" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    render(<LabelsBudgetsPanel userId={1} />);
    fireEvent.click(screen.getByText("Labels and budgets"));
    fireEvent.click(screen.getByRole("button", { name: "Add new label" }));

    const input = await screen.findByLabelText("New label name");
    const row = input.closest("tr");
    expect(row).not.toBeNull();
    fireEvent.click(within(row!).getByRole("button", { name: "Delete" }));

    expect(screen.queryByLabelText("New label name")).not.toBeInTheDocument();
    expect(fetchMock).not.toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/labels/"),
      expect.objectContaining({ method: "DELETE" }),
    );
  });

  it("renames a label from the bottom save button", async () => {
    const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.includes("/api/v1/labels") && init?.method === "PATCH") {
        return json({ ...label, name: "Groceries" });
      }
      if (url.includes("/api/v1/labels")) {
        return json({ labels: [label] });
      }
      if (url.includes("/api/v1/budgets")) {
        return json({ budgets: [budget] });
      }
      return json({ error: { code: "not_found", message: "not found" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    render(<LabelsBudgetsPanel userId={1} />);
    fireEvent.click(screen.getByText("Labels and budgets"));

    const input = await screen.findByDisplayValue("Food");
    fireEvent.change(input, { target: { value: "Groceries" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith(
        "/api/v1/labels/1",
        expect.objectContaining({
          method: "PATCH",
          body: JSON.stringify({ name: "Groceries" }),
        }),
      );
    });
  });

  it("creates a money in label without a budget field", async () => {
    const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.includes("/api/v1/labels") && init?.method === "POST") {
        return json({
          id: 2,
          user_id: 1,
          name: "Salary",
          kind: "in",
          created_at: "2026-11-12T20:00:00Z",
        });
      }
      if (url.includes("/api/v1/labels")) {
        return json({
          labels: [label, { ...label, id: 2, name: "Salary", kind: "in" }],
        });
      }
      if (url.includes("/api/v1/budgets")) {
        return json({ budgets: [budget] });
      }
      return json({ error: { code: "not_found", message: "not found" } });
    });
    vi.stubGlobal("fetch", fetchMock);

    render(<LabelsBudgetsPanel userId={1} />);
    fireEvent.click(screen.getByText("Labels and budgets"));
    fireEvent.click(screen.getByRole("tab", { name: "Money in labels" }));

    expect(await screen.findByDisplayValue("Salary")).toBeInTheDocument();
    expect(screen.queryByDisplayValue("Food")).not.toBeInTheDocument();
    expect(
      screen.queryByLabelText("Monthly budget for Salary"),
    ).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Add new label" }));
    const input = await screen.findByLabelText("New label name");
    fireEvent.change(input, { target: { value: "Bonus" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith(
        "/api/v1/labels",
        expect.objectContaining({
          method: "POST",
          body: JSON.stringify({ name: "Bonus", user_id: 1, kind: "in" }),
        }),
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
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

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
