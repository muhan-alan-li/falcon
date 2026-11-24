import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { OnboardingPage } from "./OnboardingPage";

vi.mock("react-plaid-link", () => ({
  usePlaidLink: () => ({ open: vi.fn(), ready: false }),
}));

afterEach(() => {
  cleanup();
  window.sessionStorage.clear();
  vi.unstubAllGlobals();
});

describe("OnboardingPage", () => {
  it("shows the welcome step and the bank connection action", () => {
    render(
      <MemoryRouter initialEntries={["/u/1/onboarding"]}>
        <Routes>
          <Route path="/u/:userId/onboarding" element={<OnboardingPage />} />
        </Routes>
      </MemoryRouter>,
    );

    expect(screen.getByText("Welcome")).toBeInTheDocument();
    expect(
      screen.getByText(/The first import covers 90 days/),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Connect a bank" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: "Import a CSV instead" }),
    ).not.toBeInTheDocument();
  });

  it("rejects an empty selection on the review step", async () => {
    window.sessionStorage.setItem(
      "plaid-onboarding:1",
      JSON.stringify({
        step: "review",
        linkToken: "link-sandbox",
        itemId: 10,
        institutionName: "Test Bank",
        candidates: [
          {
            plaid_account_id: "acc-1",
            account_id: null,
            name: "Checking",
            official_name: "Checking",
            mask: "1234",
            type: "depository",
            subtype: "checking",
            currency: "CAD",
            supported: true,
            unsupported_reason: "",
            import_from: null,
            mapped: false,
          },
        ],
        review: {
          "acc-1": {
            selected: false,
            name: "Checking",
            importFrom: "2026-08-01",
          },
        },
      }),
    );

    render(
      <MemoryRouter initialEntries={["/u/1/onboarding"]}>
        <Routes>
          <Route path="/u/:userId/onboarding" element={<OnboardingPage />} />
        </Routes>
      </MemoryRouter>,
    );

    expect(await screen.findByText("Review accounts")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    expect(
      await screen.findByText("Select at least one account."),
    ).toBeInTheDocument();
  });
});
