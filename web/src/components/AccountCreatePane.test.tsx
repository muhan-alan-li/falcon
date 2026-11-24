import { afterEach, describe, expect, it, vi } from "vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { AccountCreatePane } from "./AccountCreatePane";

function json(body: unknown, status = 200): Promise<Response> {
  return Promise.resolve(
    new Response(JSON.stringify(body), {
      status,
      headers: { "Content-Type": "application/json" },
    }),
  );
}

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

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("AccountCreatePane", () => {
  it("creates a manual account with no import format", async () => {
    const fetchMock = vi.fn(() => json(created, 201));
    vi.stubGlobal("fetch", fetchMock);
    const onSaved = vi.fn();
    const onClose = vi.fn();

    render(
      <AccountCreatePane userId={1} onClose={onClose} onSaved={onSaved} />,
    );

    fireEvent.change(screen.getByLabelText("Account name"), {
      target: { value: " Wallet " },
    });
    fireEvent.change(screen.getByLabelText("Type"), {
      target: { value: "savings" },
    });
    fireEvent.change(screen.getByLabelText("Currency"), {
      target: { value: "usd" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Create account" }));

    await waitFor(() =>
      expect(fetchMock).toHaveBeenCalledWith(
        "/api/v1/accounts",
        expect.objectContaining({
          method: "POST",
          body: JSON.stringify({
            user_id: 1,
            name: "Wallet",
            type: "savings",
            currency: "USD",
            format: "",
          }),
        }),
      ),
    );
    await waitFor(() => expect(onSaved).toHaveBeenCalledWith(created));
    expect(onClose).toHaveBeenCalled();
  });

  it("shows a validation message for a bad currency", async () => {
    const fetchMock = vi.fn(() => json(created, 201));
    vi.stubGlobal("fetch", fetchMock);

    render(
      <AccountCreatePane userId={1} onClose={() => {}} onSaved={() => {}} />,
    );

    fireEvent.change(screen.getByLabelText("Account name"), {
      target: { value: "Wallet" },
    });
    fireEvent.change(screen.getByLabelText("Currency"), {
      target: { value: "12" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Create account" }));

    expect(
      await screen.findByText("Currency must be three letters."),
    ).toBeInTheDocument();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("shows the server error when creation fails", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(() =>
        json(
          { error: { code: "conflict", message: "name already used" } },
          409,
        ),
      ),
    );

    render(
      <AccountCreatePane userId={1} onClose={() => {}} onSaved={() => {}} />,
    );

    fireEvent.change(screen.getByLabelText("Account name"), {
      target: { value: "Wallet" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Create account" }));

    expect(await screen.findByText("name already used")).toBeInTheDocument();
  });
});
