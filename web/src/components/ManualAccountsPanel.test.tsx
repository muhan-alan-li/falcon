import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { Account } from "../api/types";
import { ManualAccountsPanel } from "./ManualAccountsPanel";

function account(
  id: number,
  name: string,
  overrides: Partial<Account> = {},
): Account {
  return {
    id,
    user_id: 1,
    name,
    type: "chequing",
    currency: "CAD",
    format: "",
    plaid_linked: false,
    created_at: "2026-11-23T20:00:00Z",
    ...overrides,
  };
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("ManualAccountsPanel", () => {
  it("starts collapsed and shows the account count", () => {
    const { container } = render(
      <ManualAccountsPanel
        accounts={[
          account(1, "Wallet"),
          account(2, "Savings", { plaid_linked: true }),
        ]}
      />,
    );

    expect(container.querySelector("details")?.open).toBe(false);
    expect(screen.getByText("Manual accounts")).toBeInTheDocument();
    expect(screen.getByText("1 account")).toBeInTheDocument();
  });

  it("lists manual accounts without the bank linked ones", async () => {
    render(
      <ManualAccountsPanel
        accounts={[
          account(1, "Wallet"),
          account(2, "RBC Chequing", { plaid_linked: true }),
          account(3, "Amex", {
            type: "credit_card",
            format: "amex_ca",
          }),
        ]}
      />,
    );

    fireEvent.click(screen.getByText("Manual accounts"));

    expect(
      await screen.findByRole("columnheader", { name: "Account" }),
    ).toBeInTheDocument();
    const rows = screen.getByRole("table").querySelectorAll("tbody tr");
    expect(rows).toHaveLength(2);
    expect(rows[0]).toHaveTextContent("Wallet");
    expect(rows[0]).toHaveTextContent("Chequing");
    expect(rows[0]).toHaveTextContent("CAD");
    expect(rows[0]).toHaveTextContent("None");
    expect(rows[1]).toHaveTextContent("Amex");
    expect(rows[1]).toHaveTextContent("Credit card");
    expect(rows[1]).toHaveTextContent("amex_ca");
    expect(screen.queryByText("RBC Chequing")).not.toBeInTheDocument();
  });

  it("shows an empty message when no manual account exists", () => {
    render(<ManualAccountsPanel accounts={[]} />);
    fireEvent.click(screen.getByText("Manual accounts"));

    expect(screen.getByText("0 accounts")).toBeInTheDocument();
    expect(
      screen.getByText("No manual accounts. Use New account to add one."),
    ).toBeInTheDocument();
  });
});
