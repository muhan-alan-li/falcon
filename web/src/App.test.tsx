import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { App } from "./App";

function json(body: unknown, status = 200): Promise<Response> {
  return Promise.resolve(
    new Response(JSON.stringify(body), {
      status,
      headers: { "Content-Type": "application/json" },
    }),
  );
}

function session(connectionsEnabled: boolean) {
  return {
    user: { id: 1, name: "Alex", email: "alex@example.com" },
    users: [{ id: 1, name: "Alex", email: "alex@example.com" }],
    plaid_enabled: true,
    connections_enabled: connectionsEnabled,
    classify_enabled: false,
  };
}

function renderApp(path: string, connectionsEnabled: boolean) {
  vi.stubGlobal(
    "fetch",
    vi.fn((input: RequestInfo | URL) => {
      const url = String(input);
      if (url.includes("/auth/me")) {
        return json(session(connectionsEnabled));
      }
      if (url.includes("/plaid/items")) {
        return json({ items: [] });
      }
      if (url.includes("/imports")) {
        return json({ imports: [] });
      }
      if (url.includes("/accounts")) {
        return json({ accounts: [] });
      }
      return json({ error: { code: "not_found", message: "not found" } }, 404);
    }),
  );
  render(
    <MemoryRouter initialEntries={[path]}>
      <App />
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("App view flag", () => {
  it("sends a user without Connections to Imports", async () => {
    renderApp("/u/1/connections", false);

    expect(
      await screen.findByRole("heading", { name: "Imports" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("heading", { name: "Connections" }),
    ).not.toBeInTheDocument();
  });

  it("sends a user with Connections away from Imports", async () => {
    renderApp("/u/1/imports", true);

    expect(
      await screen.findByRole("heading", { name: "Connections" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("heading", { name: "Imports" }),
    ).not.toBeInTheDocument();
  });
});
