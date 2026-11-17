import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { SpaceLayout } from "./SpaceLayout";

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
  spaces: [
    { id: 1, kind: "personal", name: "Alex" },
    { id: 3, kind: "shared", name: "Shared" },
  ],
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function renderSpace(path: string) {
  vi.stubGlobal(
    "fetch",
    vi.fn((input: RequestInfo | URL) => {
      if (String(input).includes("/api/v1/auth/me")) {
        return json(session);
      }
      return json({ error: { code: "not_found", message: "not found" } });
    }),
  );
  render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path="/s/:spaceId" element={<SpaceLayout />}>
          <Route path="transactions" element={<p>Transactions page</p>} />
          <Route path="dashboard" element={<p>Dashboard page</p>} />
        </Route>
      </Routes>
    </MemoryRouter>,
  );
}

describe("SpaceLayout", () => {
  it("lists the spaces of the user and marks the active space", async () => {
    renderSpace("/s/1/transactions");

    const picker = await screen.findByLabelText("Active space");
    expect(picker).toHaveValue("1");
    expect(screen.getByRole("option", { name: "Alex" })).toBeInTheDocument();
    expect(screen.getByRole("option", { name: "Shared" })).toBeInTheDocument();
    expect(screen.getByText("Transactions page")).toBeInTheDocument();
  });

  it("keeps the current page when the user changes the space", async () => {
    renderSpace("/s/1/transactions");

    const picker = await screen.findByLabelText("Active space");
    fireEvent.change(picker, { target: { value: "3" } });

    await waitFor(() => {
      expect(picker).toHaveValue("3");
    });
    expect(screen.getByText("Transactions page")).toBeInTheDocument();
  });

  it("sends a user with an unknown space to the first space", async () => {
    renderSpace("/s/99/transactions");

    expect(await screen.findByText("Dashboard page")).toBeInTheDocument();
  });
});
