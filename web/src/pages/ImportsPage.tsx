import { useState, type FormEvent } from "react";
import { useNavigate } from "react-router-dom";
import { api, apiErrorMessage } from "../api/client";
import type { ImportRecord } from "../api/types";
import { AccountCreatePane } from "../components/AccountCreatePane";
import { EmptyState } from "../components/EmptyState";
import { ManualAccountsPanel } from "../components/ManualAccountsPanel";
import { Notice } from "../components/Notice";
import { PageHead } from "../components/PageHead";
import { useDocumentTitle } from "../hooks/useDocumentTitle";
import { useQuery } from "../hooks/useQuery";
import { useSession } from "../hooks/useSession";
import { useUserId } from "../hooks/useUserId";
import { formatTimestamp } from "../lib/period";

const MAX_FILE_SIZE = 64 * 1024 * 1024;

function periodLabel(record: ImportRecord): string {
  if (record.period_start && record.period_end) {
    return `${record.period_start} – ${record.period_end}`;
  }
  if (record.period_start) {
    return record.period_start;
  }
  if (record.period_end) {
    return `– ${record.period_end}`;
  }
  return "—";
}

function formatFileSize(bytes: number): string {
  if (bytes < 1024) {
    return `${bytes} B`;
  }
  if (bytes < 1024 * 1024) {
    return `${(bytes / 1024).toFixed(1)} KB`;
  }
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

function validateUpload(input: {
  file: File | null;
  accountId: string;
  periodStart: string;
  periodEnd: string;
}): string | null {
  if (!input.file) {
    return "Select a CSV or PDF file.";
  }
  const name = input.file.name.toLowerCase();
  if (!name.endsWith(".csv") && !name.endsWith(".pdf")) {
    return "The file must be a .csv or .pdf file.";
  }
  if (input.file.size > MAX_FILE_SIZE) {
    return "The file must be 64 MiB or smaller.";
  }
  if (input.accountId === "") {
    return "Select an account.";
  }
  if (input.periodStart === "" || input.periodEnd === "") {
    return "Set the start date and the end date.";
  }
  if (input.periodStart > input.periodEnd) {
    return "The start date must not be after the end date.";
  }
  return null;
}

export function ImportsPage() {
  useDocumentTitle("Imports");
  const navigate = useNavigate();
  const userId = useUserId();
  const session = useSession();
  const readOnly = session !== null && session.user.id !== userId;
  const data = useQuery(
    async (signal) => {
      const [imports, accounts] = await Promise.all([
        api.listImports(userId, signal),
        api.listAccounts(userId, signal),
      ]);
      return { imports, accounts };
    },
    [userId],
  );

  const [file, setFile] = useState<File | null>(null);
  const [accountId, setAccountId] = useState("");
  const [periodStart, setPeriodStart] = useState("");
  const [periodEnd, setPeriodEnd] = useState("");
  const [dragActive, setDragActive] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [serverError, setServerError] = useState<string | null>(null);
  const [attempted, setAttempted] = useState(false);
  const [creatingAccount, setCreatingAccount] = useState(false);

  const rows = data.data?.imports ?? [];
  const accounts = data.data?.accounts ?? [];
  const importAccounts = accounts.filter((account) => !account.plaid_linked);
  const names = new Map(accounts.map((account) => [account.id, account.name]));

  const validationError = validateUpload({
    file,
    accountId,
    periodStart,
    periodEnd,
  });
  const error = serverError ?? (attempted ? validationError : null);
  const uploadDisabled = uploading || (attempted && validationError !== null);

  function selectFile(next: File | null) {
    setFile(next);
    setServerError(null);
  }

  async function upload(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setAttempted(true);
    setDragActive(false);
    if (!file || validationError !== null) {
      setServerError(null);
      return;
    }
    setServerError(null);
    setUploading(true);
    try {
      await api.importStatement({
        file,
        accountId: Number(accountId),
        periodStart,
        periodEnd,
      });
      navigate(
        `/u/${userId}/transactions?account_id=${accountId}&from=${periodStart}&to=${periodEnd}`,
      );
    } catch (cause) {
      setServerError(apiErrorMessage(cause));
    } finally {
      setUploading(false);
      setDragActive(false);
    }
  }

  return (
    <>
      <PageHead
        title="Imports"
        actions={
          readOnly ? undefined : (
            <button
              type="button"
              className="btn btn-secondary"
              onClick={() => setCreatingAccount(true)}
            >
              New account
            </button>
          )
        }
      />

      {data.error ? <Notice>{data.error}</Notice> : null}
      {error ? <Notice>{error}</Notice> : null}

      <form
        method="post"
        className="form-card import-form"
        aria-label="Upload a statement"
        noValidate
        onSubmit={upload}
      >
        <div className="panel-head">
          <h2 className="section-title">Upload a statement</h2>
        </div>
        <div className="form-grid">
          <div className="field span-2">
            <span className="field-label">Statement file</span>
            <label
              className={dragActive ? "dropzone dropzone-active" : "dropzone"}
              aria-disabled={uploading || undefined}
              onDragEnter={(event) => {
                event.preventDefault();
                if (!uploading) {
                  setDragActive(true);
                }
              }}
              onDragOver={(event) => {
                event.preventDefault();
                if (!uploading) {
                  setDragActive(true);
                }
              }}
              onDragLeave={() => setDragActive(false)}
              onDrop={(event) => {
                event.preventDefault();
                setDragActive(false);
                if (uploading) {
                  return;
                }
                selectFile(event.dataTransfer.files[0] ?? null);
              }}
            >
              <input
                type="file"
                name="file"
                accept=".csv,.pdf"
                className="sr-only"
                aria-label="Statement file"
                disabled={uploading}
                onChange={(event) => {
                  selectFile(event.target.files?.[0] ?? null);
                }}
              />
              <span className="dropzone-hint">
                Drop a CSV or PDF file here or click to choose a file.
              </span>
              {file ? (
                <span className="dropzone-file">
                  {file.name} · {formatFileSize(file.size)}
                </span>
              ) : null}
            </label>
          </div>
          <label className="field span-2">
            <span className="field-label">Account</span>
            <select
              name="account_id"
              value={accountId}
              onChange={(event) => {
                setAccountId(event.target.value);
                setServerError(null);
              }}
              required
              disabled={uploading}
              className="select"
            >
              <option value="">Select an account</option>
              {importAccounts.map((account) => (
                <option key={account.id} value={account.id}>
                  {account.name}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            <span className="field-label">Start date</span>
            <input
              type="date"
              name="period_start"
              value={periodStart}
              onChange={(event) => {
                setPeriodStart(event.target.value);
                setServerError(null);
              }}
              required
              disabled={uploading}
              className="input"
            />
          </label>
          <label className="field">
            <span className="field-label">End date</span>
            <input
              type="date"
              name="period_end"
              value={periodEnd}
              onChange={(event) => {
                setPeriodEnd(event.target.value);
                setServerError(null);
              }}
              required
              disabled={uploading}
              className="input"
            />
          </label>
        </div>
        <div className="form-actions">
          <button
            type="submit"
            className="btn btn-primary"
            disabled={uploadDisabled}
            aria-busy={uploading || undefined}
          >
            {uploading ? "Uploading…" : "Upload"}
          </button>
          {uploading ? (
            <span className="muted" role="status">
              Uploading the statement.
            </span>
          ) : null}
        </div>
      </form>

      <div className="table-card">
        <div className="table-wrap">
          <table className="data-table import-table">
            <thead>
              <tr>
                <th>File</th>
                <th>Account</th>
                <th>Period</th>
                <th className="cell-amount">Rows</th>
                <th>Imported</th>
              </tr>
            </thead>
            <tbody>
              {data.loading && !data.data ? (
                <tr>
                  <td colSpan={5} className="empty">
                    Loading imports…
                  </td>
                </tr>
              ) : rows.length === 0 ? (
                <tr>
                  <td colSpan={5} className="empty">
                    <EmptyState inline title="No imports">
                      Run the import command to add a statement.
                    </EmptyState>
                  </td>
                </tr>
              ) : (
                rows.map((record) => (
                  <tr key={record.id}>
                    <td>
                      <span className="source">{record.file_name}</span>
                    </td>
                    <td>
                      {record.account_name ??
                        names.get(record.account_id) ??
                        ""}
                    </td>
                    <td className="cell-date">{periodLabel(record)}</td>
                    <td className="cell-amount">{record.row_count}</td>
                    <td className="cell-date">
                      {formatTimestamp(record.imported_at)}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>

      <ManualAccountsPanel accounts={accounts} />

      {creatingAccount ? (
        <AccountCreatePane
          userId={userId}
          onClose={() => setCreatingAccount(false)}
          onSaved={(account) => {
            setAccountId(String(account.id));
            data.reload();
          }}
        />
      ) : null}
    </>
  );
}
