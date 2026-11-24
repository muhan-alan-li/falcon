import { afterEach, describe, expect, it, vi } from "vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { UserLayout } from "./UserLayout";

function json(body: unknown): Promise<Response> {
  return Promise.resolve(
    new Response(JSON.stringify(body), {
      status: 200,
      headers: { "Content-Type": "application/json" },
    }),
  );
}

const session = {
  user: { id: 1, name: "Alex", email: "alex.work@example.com" },
  users: [
    { id: 1, name: "Alex", email: "alex.work@example.com" },
    { id: 3, name: "Sam", email: "sam@example.com" },
  ],
  plaid_enabled: true,
  connections_enabled: false,
  classify_enabled: false,
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function renderUsers(path: string, data = session) {
  vi.stubGlobal(
    "fetch",
    vi.fn((input: RequestInfo | URL) => {
      if (String(input).includes("/api/v1/auth/me")) {
        return json(data);
      }
      return json({ error: { code: "not_found", message: "not found" } });
    }),
  );
  render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path="/u/:userId" element={<UserLayout />}>
          <Route path="transactions" element={<p>Transactions page</p>} />
          <Route path="dashboard" element={<p>Dashboard page</p>} />
        </Route>
      </Routes>
    </MemoryRouter>,
  );
}

describe("UserLayout", () => {
  it("lists the users and marks the viewed user", async () => {
    renderUsers("/u/1/transactions");

    const picker = await screen.findByLabelText("Viewing user");
    expect(picker).toHaveValue("1");
    expect(screen.getByRole("option", { name: "Alex" })).toBeInTheDocument();
    expect(screen.getByRole("option", { name: "Sam" })).toBeInTheDocument();
    expect(screen.getByText("Transactions page")).toBeInTheDocument();
  });

  it("keeps the current page when the user changes the view", async () => {
    renderUsers("/u/1/transactions");

    const picker = await screen.findByLabelText("Viewing user");
    fireEvent.change(picker, { target: { value: "3" } });

    await waitFor(() => {
      expect(picker).toHaveValue("3");
    });
    expect(screen.getByText("Transactions page")).toBeInTheDocument();
  });

  it("sends a user with an unknown user id to the current user", async () => {
    renderUsers("/u/99/transactions");

    expect(await screen.findByText("Dashboard page")).toBeInTheDocument();
  });

  it("shows Imports when Connections is disabled", async () => {
    renderUsers("/u/1/transactions");

    expect(
      await screen.findByRole("link", { name: "Imports" }),
    ).toHaveAttribute("href", "/u/1/imports");
    expect(
      screen.queryByRole("link", { name: "Connections" }),
    ).not.toBeInTheDocument();
  });

  it("shows Connections when Connections is enabled", async () => {
    renderUsers("/u/1/transactions", {
      ...session,
      connections_enabled: true,
    });

    expect(
      await screen.findByRole("link", { name: "Connections" }),
    ).toHaveAttribute("href", "/u/1/connections");
    expect(
      screen.queryByRole("link", { name: "Imports" }),
    ).not.toBeInTheDocument();
  });
});
