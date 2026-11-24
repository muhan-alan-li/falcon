import { afterEach, describe, expect, it, vi } from "vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { ImportsPage } from "./ImportsPage";

function json(body: unknown, status = 200): Promise<Response> {
  return Promise.resolve(
    new Response(JSON.stringify(body), {
      status,
      headers: { "Content-Type": "application/json" },
    }),
  );
}

const account = {
  id: 1,
  user_id: 1,
  name: "Amex",
  type: "credit_card",
  currency: "CAD",
  format: "amex_ca",
  plaid_linked: false,
  created_at: "2026-11-12T20:00:00Z",
};

const importRecord = {
  id: 1,
  account_id: 1,
  file_name: "activity.csv",
  stored_path: "imports/abc-activity.csv",
  sha256: "abc123",
  format: "amex_ca",
  period_start: "2026-10-01",
  period_end: "2026-10-31",
  row_count: 40,
  imported_at: "2026-11-12T20:00:00Z",
};

function mockApi(post: () => Promise<Response>) {
  const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input);
    if (url.includes("/api/v1/imports") && init?.method === "POST") {
      return post();
    }
    if (url.includes("/api/v1/imports")) {
      return json({ imports: [importRecord] });
    }
    if (url.includes("/api/v1/accounts")) {
      return json({ accounts: [account] });
    }
    return json({ error: { code: "not_found", message: "not found" } }, 404);
  });
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

function LocationProbe() {
  const location = useLocation();
  return <div>{location.pathname + location.search}</div>;
}

function renderImports() {
  return render(
    <MemoryRouter initialEntries={["/u/1/imports"]}>
      <Routes>
        <Route path="/u/:userId/imports" element={<ImportsPage />} />
        <Route path="/u/:userId/transactions" element={<LocationProbe />} />
      </Routes>
    </MemoryRouter>,
  );
}

function selectFile(name = "activity.csv") {
  const file = new File(["date,amount\n"], name, { type: "text/csv" });
  fireEvent.change(screen.getByLabelText("Statement file"), {
    target: { files: [file] },
  });
  return file;
}

function fillForm() {
  selectFile();
  fireEvent.change(screen.getByLabelText("Account"), {
    target: { value: "1" },
  });
  fireEvent.change(screen.getByLabelText("Start date"), {
    target: { value: "2026-10-01" },
  });
  fireEvent.change(screen.getByLabelText("End date"), {
    target: { value: "2026-10-31" },
  });
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("ImportsPage", () => {
  it("accepts a dropped file and shows its name", async () => {
    mockApi(() => json({ import: importRecord, row_count: 40 }, 201));
    renderImports();

    expect(await screen.findByText("Manual accounts")).toBeInTheDocument();
    const hint = await screen.findByText(/Drop a CSV or PDF file here/);
    const dropzone = hint.closest("label");
    expect(dropzone).not.toBeNull();

    const file = new File(["date,amount\n"], "activity.csv", {
      type: "text/csv",
    });
    fireEvent.drop(dropzone as HTMLElement, {
      dataTransfer: { files: [file] },
    });

    expect(
      await screen.findByText(/activity\.csv/, { selector: ".dropzone-file" }),
    ).toBeInTheDocument();
  });

  it("shows a validation message and sends no upload request when the form is empty", async () => {
    const fetchMock = mockApi(() =>
      json({ import: importRecord, row_count: 40 }, 201),
    );
    renderImports();

    await screen.findByLabelText("Account");
    fireEvent.click(screen.getByRole("button", { name: "Upload" }));

    expect(
      await screen.findByText("Select a CSV or PDF file."),
    ).toBeInTheDocument();
    const posts = fetchMock.mock.calls.filter(
      ([, init]) => init?.method === "POST",
    );
    expect(posts).toHaveLength(0);
  });

  it("uploads the statement and navigates to the transactions page", async () => {
    const fetchMock = mockApi(() =>
      json({ import: importRecord, row_count: 40 }, 201),
    );
    renderImports();

    await screen.findByLabelText("Account");
    fillForm();
    fireEvent.click(screen.getByRole("button", { name: "Upload" }));

    expect(
      await screen.findByText(
        "/u/1/transactions?account_id=1&from=2026-10-01&to=2026-10-31",
      ),
    ).toBeInTheDocument();

    const postCall = fetchMock.mock.calls.find(
      ([, init]) => init?.method === "POST",
    );
    expect(postCall).toBeDefined();
    if (!postCall) {
      throw new Error("The upload request is missing.");
    }
    const init = postCall[1];
    const body = init?.body as FormData;
    expect(body).toBeInstanceOf(FormData);
    expect(body.get("account_id")).toBe("1");
    expect(body.get("period_start")).toBe("2026-10-01");
    expect(body.get("period_end")).toBe("2026-10-31");
    expect((body.get("file") as File).name).toBe("activity.csv");
    expect((init?.headers as Headers).has("Content-Type")).toBe(false);
  });

  it("shows the duplicate hash error and keeps the form values", async () => {
    const message =
      "activity.csv was imported for Amex on 2026-10-01 (abc123456789).";
    mockApi(() => json({ error: { code: "duplicate_hash", message } }, 409));
    renderImports();

    await screen.findByLabelText("Account");
    fillForm();
    fireEvent.click(screen.getByRole("button", { name: "Upload" }));

    expect(await screen.findByText(message)).toBeInTheDocument();
    expect(
      screen.getByText(/activity\.csv/, { selector: ".dropzone-file" }),
    ).toBeInTheDocument();
    expect(screen.getByLabelText("Account")).toHaveValue("1");
    expect(screen.getByLabelText("Start date")).toHaveValue("2026-10-01");
    expect(screen.getByLabelText("End date")).toHaveValue("2026-10-31");
  });

  it("creates a manual account and selects it for import", async () => {
    const manual = {
      ...account,
      id: 9,
      name: "Wallet",
      type: "chequing",
      format: "",
    };
    let created = false;
    const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.includes("/api/v1/accounts") && init?.method === "POST") {
        created = true;
        return json(manual, 201);
      }
      if (url.includes("/api/v1/accounts")) {
        return json({ accounts: created ? [account, manual] : [account] });
      }
      if (url.includes("/api/v1/imports")) {
        return json({ imports: [] });
      }
      return json({ error: { code: "not_found", message: "not found" } }, 404);
    });
    vi.stubGlobal("fetch", fetchMock);

    renderImports();

    fireEvent.click(await screen.findByRole("button", { name: "New account" }));
    expect(
      await screen.findByRole("dialog", { name: "New account" }),
    ).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText("Account name"), {
      target: { value: "Wallet" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Create account" }));

    await waitFor(() =>
      expect(screen.getByLabelText("Account")).toHaveValue("9"),
    );
    expect(screen.getByRole("option", { name: "Wallet" })).toBeInTheDocument();
  });

  it("hides a Plaid account", async () => {
    const plaidAccount = {
      ...account,
      id: 2,
      name: "RBC Chequing",
      plaid_linked: true,
    };
    const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.includes("/api/v1/imports") && init?.method === "POST") {
        return json({ import: importRecord, row_count: 40 }, 201);
      }
      if (url.includes("/api/v1/imports")) {
        return json({ imports: [importRecord] });
      }
      if (url.includes("/api/v1/accounts")) {
        return json({ accounts: [account, plaidAccount] });
      }
      return json({ error: { code: "not_found", message: "not found" } }, 404);
    });
    vi.stubGlobal("fetch", fetchMock);

    renderImports();

    await screen.findByLabelText("Account");
    expect(screen.getByRole("option", { name: "Amex" })).toBeInTheDocument();
    expect(screen.queryByRole("option", { name: "RBC Chequing" })).toBeNull();
    expect(screen.queryByText(/CSV fallback/)).toBeNull();
  });

  it("uploads a PDF statement and navigates to the transactions page", async () => {
    const fetchMock = mockApi(() =>
      json({ import: importRecord, row_count: 40 }, 201),
    );
    renderImports();

    await screen.findByLabelText("Account");
    selectFile("Visa Statement.pdf");
    fireEvent.change(screen.getByLabelText("Account"), {
      target: { value: "1" },
    });
    fireEvent.change(screen.getByLabelText("Start date"), {
      target: { value: "2026-10-01" },
    });
    fireEvent.change(screen.getByLabelText("End date"), {
      target: { value: "2026-10-31" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Upload" }));

    expect(
      await screen.findByText(
        "/u/1/transactions?account_id=1&from=2026-10-01&to=2026-10-31",
      ),
    ).toBeInTheDocument();

    const postCall = fetchMock.mock.calls.find(
      ([, init]) => init?.method === "POST",
    );
    expect(postCall).toBeDefined();
    if (!postCall) {
      throw new Error("The upload request is missing.");
    }
    const body = postCall[1]?.body as FormData;
    expect((body.get("file") as File).name).toBe("Visa Statement.pdf");
  });

  it("rejects a file that is not a CSV or PDF", async () => {
    const fetchMock = mockApi(() =>
      json({ import: importRecord, row_count: 40 }, 201),
    );
    renderImports();

    await screen.findByLabelText("Account");
    const file = new File(["x"], "statement.txt", { type: "text/plain" });
    fireEvent.change(screen.getByLabelText("Statement file"), {
      target: { files: [file] },
    });
    fireEvent.change(screen.getByLabelText("Account"), {
      target: { value: "1" },
    });
    fireEvent.change(screen.getByLabelText("Start date"), {
      target: { value: "2026-10-01" },
    });
    fireEvent.change(screen.getByLabelText("End date"), {
      target: { value: "2026-10-31" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Upload" }));

    expect(
      await screen.findByText("The file must be a .csv or .pdf file."),
    ).toBeInTheDocument();
    const posts = fetchMock.mock.calls.filter(
      ([, init]) => init?.method === "POST",
    );
    expect(posts).toHaveLength(0);
  });
});
