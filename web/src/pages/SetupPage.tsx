import { useEffect, useState, type FormEvent } from "react";
import { api, apiErrorMessage } from "../api/client";
import type { AccountType, LabelWithCount } from "../api/types";
import { EmptyState } from "../components/EmptyState";
import { Notice } from "../components/Notice";
import { PageHead } from "../components/PageHead";
import { useDocumentTitle } from "../hooks/useDocumentTitle";
import { useQuery } from "../hooks/useQuery";
import { useSpaceId } from "../hooks/useSpaceId";
import { formatMinor, parseMoneyInput } from "../lib/money";

const TYPE_LABELS: Record<AccountType, string> = {
  chequing: "Chequing",
  savings: "Savings",
  credit_card: "Credit card",
};

interface LabelsAndBudgets {
  labels: LabelWithCount[];
  budgets: Map<number, number>;
}

export function SetupPage() {
  useDocumentTitle("Setup");

  const spaceId = useSpaceId();
  const accounts = useQuery(
    (signal) => api.listAccounts(spaceId, signal),
    [spaceId],
  );
  const formats = useQuery((signal) => api.listFormats(signal), []);
  const labelData = useQuery<LabelsAndBudgets>(
    async (signal) => {
      const [labels, budgets] = await Promise.all([
        api.listLabels(spaceId, signal),
        api.listBudgets(spaceId, signal),
      ]);
      const budgetMap = new Map<number, number>();
      for (const budget of budgets) {
        budgetMap.set(budget.label_id, budget.amount_minor);
      }
      return { labels, budgets: budgetMap };
    },
    [spaceId],
  );

  const [accountName, setAccountName] = useState("");
  const [accountType, setAccountType] = useState<AccountType>("chequing");
  const [accountCurrency, setAccountCurrency] = useState("CAD");
  const [accountFormat, setAccountFormat] = useState("");
  const [accountError, setAccountError] = useState<string | null>(null);
  const [accountSaving, setAccountSaving] = useState(false);

  const [labelName, setLabelName] = useState("");
  const [labelError, setLabelError] = useState<string | null>(null);
  const [labelSaving, setLabelSaving] = useState(false);

  const [budgetValues, setBudgetValues] = useState<Record<number, string>>({});
  const [budgetError, setBudgetError] = useState<string | null>(null);
  const [budgetSaved, setBudgetSaved] = useState(false);
  const [budgetSaving, setBudgetSaving] = useState(false);

  useEffect(() => {
    const data = labelData.data;
    if (!data) {
      return;
    }
    setBudgetValues((current) => {
      const next: Record<number, string> = { ...current };
      for (const label of data.labels) {
        if (next[label.id] === undefined) {
          const amount = data.budgets.get(label.id);
          next[label.id] = amount === undefined ? "" : formatMinor(amount);
        }
      }
      const ids = new Set(data.labels.map((label) => label.id));
      for (const key of Object.keys(next)) {
        if (!ids.has(Number(key))) {
          delete next[Number(key)];
        }
      }
      return next;
    });
  }, [labelData.data]);

  async function createAccount(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setAccountError(null);
    setAccountSaving(true);
    try {
      await api.createAccount({
        space_id: spaceId,
        name: accountName,
        type: accountType,
        currency: accountCurrency,
        format: selectedFormat,
      });
      setAccountName("");
      accounts.reload();
    } catch (cause) {
      setAccountError(apiErrorMessage(cause));
    } finally {
      setAccountSaving(false);
    }
  }

  async function createLabel(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setLabelError(null);
    if (labelName.trim() === "") {
      setLabelError("name is required");
      return;
    }
    setLabelSaving(true);
    try {
      await api.createLabel(labelName, spaceId);
      setLabelName("");
      labelData.reload();
    } catch (cause) {
      setLabelError(apiErrorMessage(cause));
    } finally {
      setLabelSaving(false);
    }
  }

  async function saveBudgets(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!labelData.data) {
      return;
    }
    setBudgetError(null);
    setBudgetSaved(false);

    const updates: Array<{ id: number; amount: number | null; name: string }> = [];
    for (const label of labelData.data.labels) {
      const raw = budgetValues[label.id] ?? "";
      const trimmed = raw.trim();
      if (trimmed === "") {
        updates.push({ id: label.id, amount: null, name: label.name });
        continue;
      }
      const parsed = parseMoneyInput(trimmed);
      if (!parsed.ok) {
        setBudgetError(`${label.name}: ${parsed.error}`);
        return;
      }
      if (parsed.minor < 0) {
        setBudgetError(`${label.name}: amount must not be negative`);
        return;
      }
      updates.push({ id: label.id, amount: parsed.minor, name: label.name });
    }

    setBudgetSaving(true);
    try {
      await Promise.all(
        updates.map((item) => {
          if (item.amount === null) {
            return api.deleteBudget(item.id);
          }
          return api.setBudget(item.id, item.amount);
        }),
      );
      const saved: Record<number, string> = {};
      for (const item of updates) {
        saved[item.id] = item.amount === null ? "" : formatMinor(item.amount);
      }
      setBudgetValues((current) => ({ ...current, ...saved }));
      setBudgetSaved(true);
      labelData.reload();
    } catch (cause) {
      setBudgetError(apiErrorMessage(cause));
    } finally {
      setBudgetSaving(false);
    }
  }

  const accountRows = accounts.data ?? [];
  const formatOptions = formats.data ?? [];
  const selectedFormat =
    accountFormat !== "" ? accountFormat : (formatOptions[0]?.id ?? "");
  const labels = labelData.data?.labels ?? [];

  return (
    <div className="setup-page">
      <PageHead title="Setup" />

      <div className="setup-grid">
        <section className="panel setup-panel">
          <div className="panel-head">
            <h2 className="section-title">Accounts</h2>
          </div>

          {accountError ? <Notice>{accountError}</Notice> : null}
          {accounts.error ? <Notice>{accounts.error}</Notice> : null}
          {formats.error ? <Notice>{formats.error}</Notice> : null}

          <form method="post" className="setup-form" onSubmit={createAccount}>
            <label className="field">
              <span className="field-label">Name</span>
              <input
                type="text"
                name="name"
                value={accountName}
                onChange={(event) => setAccountName(event.target.value)}
                required
                maxLength={60}
                className="input input-compact"
                placeholder="Amex"
              />
            </label>
            <label className="field">
              <span className="field-label">Type</span>
              <select
                name="type"
                value={accountType}
                onChange={(event) =>
                  setAccountType(event.target.value as AccountType)
                }
                className="select select-compact"
              >
                <option value="chequing">Chequing</option>
                <option value="savings">Savings</option>
                <option value="credit_card">Credit card</option>
              </select>
            </label>
            <label className="field">
              <span className="field-label">Format</span>
              <select
                name="format"
                value={selectedFormat}
                onChange={(event) => setAccountFormat(event.target.value)}
                required
                className="select select-compact"
              >
                {formatOptions.length === 0 ? (
                  <option value="">
                    {formats.loading ? "Loading formats…" : "No formats"}
                  </option>
                ) : null}
                {formatOptions.map((format) => (
                  <option key={format.id} value={format.id}>
                    {format.label}
                  </option>
                ))}
              </select>
            </label>
            <label className="field field-currency">
              <span className="field-label">Currency</span>
              <input
                type="text"
                name="currency"
                value={accountCurrency}
                onChange={(event) =>
                  setAccountCurrency(event.target.value.toUpperCase())
                }
                required
                maxLength={3}
                size={3}
                className="input input-compact"
                placeholder="CAD"
              />
            </label>
            <button type="submit" className="btn btn-primary btn-sm" disabled={accountSaving}>
              {accountSaving ? "Creating…" : "Create"}
            </button>
          </form>

          <div className="table-card">
            <div className="table-wrap">
              <table className="data-table data-table-compact">
                <thead>
                  <tr>
                    <th>Name</th>
                    <th>Type</th>
                    <th>Currency</th>
                  </tr>
                </thead>
                <tbody>
                  {accounts.loading && !accounts.data ? (
                    <tr>
                      <td colSpan={3} className="empty">
                        Loading accounts…
                      </td>
                    </tr>
                  ) : accountRows.length === 0 ? (
                    <tr>
                      <td colSpan={3} className="empty">
                        <EmptyState inline title="No accounts">
                          Create an account before you import a statement.
                        </EmptyState>
                      </td>
                    </tr>
                  ) : (
                    accountRows.map((account) => (
                      <tr key={account.id}>
                        <td className="payee-link">{account.name}</td>
                        <td>{TYPE_LABELS[account.type] ?? account.type}</td>
                        <td>
                          <span className="mono">{account.currency}</span>
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </div>
        </section>

        <section className="panel setup-panel">
          <div className="panel-head">
            <h2 className="section-title">Labels and budgets</h2>
          </div>

          {budgetSaved ? <Notice kind="ok">Budgets updated.</Notice> : null}
          {budgetError ? <Notice>{budgetError}</Notice> : null}
          {labelError ? <Notice>{labelError}</Notice> : null}
          {labelData.error ? <Notice>{labelData.error}</Notice> : null}

          <form method="post" className="setup-form" onSubmit={createLabel}>
            <label className="field field-grow">
              <span className="field-label">New label</span>
              <input
                type="text"
                name="label_name"
                value={labelName}
                onChange={(event) => setLabelName(event.target.value)}
                required
                maxLength={60}
                className="input input-compact"
                placeholder="Food"
              />
            </label>
            <button type="submit" className="btn btn-primary btn-sm" disabled={labelSaving}>
              {labelSaving ? "Creating…" : "Create"}
            </button>
          </form>

          <form id="save-budgets" onSubmit={saveBudgets} />
          <div className="table-card">
            <div className="table-wrap">
              <table className="data-table data-table-compact label-table">
                <thead>
                  <tr>
                    <th>Label</th>
                    <th>Monthly budget</th>
                    <th className="cell-actions">
                      <span className="sr-only">Actions</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {labelData.loading && !labelData.data ? (
                    <tr>
                      <td colSpan={3} className="empty">
                        Loading labels…
                      </td>
                    </tr>
                  ) : labels.length === 0 ? (
                    <tr>
                      <td colSpan={3} className="empty">
                        <EmptyState inline title="No labels">
                          Create the first label above.
                        </EmptyState>
                      </td>
                    </tr>
                  ) : (
                    labels.map((label) => (
                      <LabelRow
                        key={label.id}
                        label={label}
                        budgetValue={budgetValues[label.id] ?? ""}
                        onBudgetChange={(value) => {
                          setBudgetValues((current) => ({
                            ...current,
                            [label.id]: value,
                          }));
                        }}
                        onChanged={labelData.reload}
                        onError={setLabelError}
                      />
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </div>

          {labels.length > 0 ? (
            <div className="form-actions setup-actions">
              <button
                type="submit"
                form="save-budgets"
                className="btn btn-primary btn-sm"
                disabled={budgetSaving}
              >
                {budgetSaving ? "Saving…" : "Save budgets"}
              </button>
            </div>
          ) : null}
        </section>
      </div>
    </div>
  );
}

interface LabelRowProps {
  label: LabelWithCount;
  budgetValue: string;
  onBudgetChange: (value: string) => void;
  onChanged: () => void;
  onError: (message: string) => void;
}

function LabelRow({
  label,
  budgetValue,
  onBudgetChange,
  onChanged,
  onError,
}: LabelRowProps) {
  const [name, setName] = useState(label.name);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    setName(label.name);
  }, [label.name]);

  async function rename(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSaving(true);
    try {
      await api.renameLabel(label.id, name);
      onChanged();
    } catch (cause) {
      onError(apiErrorMessage(cause));
    } finally {
      setSaving(false);
    }
  }

  return (
    <tr>
      <td>
        <form method="post" className="table-name-form" onSubmit={rename}>
          <input
            type="text"
            name="name"
            value={name}
            onChange={(event) => setName(event.target.value)}
            required
            maxLength={60}
            className="input input-compact"
            aria-label="Label name"
          />
          <button
            type="submit"
            className="btn btn-secondary btn-xs"
            disabled={saving}
          >
            Save
          </button>
        </form>
      </td>
      <td>
        <input
          type="text"
          name={`budget_${label.id}`}
          value={budgetValue}
          form="save-budgets"
          inputMode="decimal"
          placeholder="0.00"
          className="input input-compact"
          aria-label={`Monthly budget for ${label.name}`}
          onChange={(event) => onBudgetChange(event.target.value)}
        />
      </td>
      <td className="cell-actions">
        <div className="row-actions">
          <button
            type="button"
            className="link-small text-danger"
            onClick={() => {
              void removeLabel(label, onChanged, onError);
            }}
          >
            Delete
          </button>
        </div>
      </td>
    </tr>
  );
}

async function removeLabel(
  label: LabelWithCount,
  onChanged: () => void,
  onError: (message: string) => void,
) {
  if (!window.confirm("Delete this label? The transactions stay.")) {
    return;
  }
  try {
    await api.deleteLabel(label.id);
    onChanged();
  } catch (cause) {
    onError(apiErrorMessage(cause));
  }
}
