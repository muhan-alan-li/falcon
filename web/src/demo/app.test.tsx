import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";

import { App } from "../App";
import { installDemoTransport, resetDemoState } from "./transport";

function renderRoute(path: string) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <App />
    </MemoryRouter>,
  );
}

describe("demo app", () => {
  beforeAll(() => {
    window.fetch = vi.fn() as unknown as typeof fetch;
    installDemoTransport();
  });

  beforeEach(() => {
    window.localStorage.clear();
    resetDemoState();
  });

  it("renders the dashboard from demo data", async () => {
    renderRoute("/u/1/dashboard");
    expect(await screen.findByText("Net spend by label")).toBeInTheDocument();
    expect(screen.getAllByText("Money in").length).toBeGreaterThan(0);
  });

  it("switches the dashboard chart to money in", async () => {
    renderRoute("/u/1/dashboard");
    const tab = await screen.findByRole("tab", { name: "Money in" });
    fireEvent.click(tab);
    expect(await screen.findByText("Money in by label")).toBeInTheDocument();
  });

  it("renders the transaction list from demo data", async () => {
    renderRoute("/u/1/transactions");
    expect(
      await screen.findByRole("heading", { name: "Transactions" }),
    ).toBeInTheDocument();
    expect((await screen.findAllByRole("row")).length).toBeGreaterThan(1);
  });

  it("renders the review queue and the labels panel", async () => {
    renderRoute("/u/1/review");
    expect(await screen.findByText("Unreviewed")).toBeInTheDocument();
    expect(screen.getByText("Labels and budgets")).toBeInTheDocument();
  });
});
