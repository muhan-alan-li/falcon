import { useEffect, useState, type FormEvent } from "react";
import { api, apiErrorMessage } from "../api/client";
import type { LabelWithCount } from "../api/types";
import { EmptyState } from "./EmptyState";
import { Notice } from "./Notice";
import { useQuery } from "../hooks/useQuery";
import { formatMinor, parseMoneyInput } from "../lib/money";

interface LabelsAndBudgets {
  labels: LabelWithCount[];
  budgets: Map<number, number>;
}

interface LabelsBudgetsPanelProps {
  userId: number;
  onChanged?: () => void;
  readOnly?: boolean;
}

export function LabelsBudgetsPanel({
  userId,
  onChanged,
  readOnly = false,
}: LabelsBudgetsPanelProps) {
  const labelData = useQuery<LabelsAndBudgets>(
    async (signal) => {
      const [labels, budgets] = await Promise.all([
        api.listLabels(userId, signal),
        api.listBudgets(userId, signal),
      ]);
      const budgetMap = new Map<number, number>();
      for (const budget of budgets) {
        budgetMap.set(budget.label_id, budget.amount_minor);
      }
      return { labels, budgets: budgetMap };
    },
    [userId],
  );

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

  function changed() {
    labelData.reload();
    onChanged?.();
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
      await api.createLabel(labelName, userId);
      setLabelName("");
      changed();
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

    const updates: Array<{ id: number; amount: number | null; name: string }> =
      [];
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
      changed();
    } catch (cause) {
      setBudgetError(apiErrorMessage(cause));
    } finally {
      setBudgetSaving(false);
    }
  }

  const labels = labelData.data?.labels ?? [];

  return (
    <details className="panel setup-panel labels-panel">
      <summary className="labels-summary">
        <h2 className="section-title">Labels and budgets</h2>
        {labelData.data ? (
          <span className="labels-summary-meta">{labels.length} labels</span>
        ) : null}
      </summary>

      <div className="labels-body">
        {readOnly ? (
          <Notice kind="ok" title="View only.">
            You can view these labels and budgets. You can only edit your own.
          </Notice>
        ) : null}
        {budgetSaved ? <Notice kind="ok">Budgets updated.</Notice> : null}
        {budgetError ? <Notice>{budgetError}</Notice> : null}
        {labelError ? <Notice>{labelError}</Notice> : null}
        {labelData.error ? <Notice>{labelData.error}</Notice> : null}

        {readOnly ? null : (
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
            <button
              type="submit"
              className="btn btn-primary btn-sm"
              disabled={labelSaving}
            >
              {labelSaving ? "Creating…" : "Create"}
            </button>
          </form>
        )}

        {readOnly ? null : <form id="save-budgets" onSubmit={saveBudgets} />}
        <div className="table-card">
          <div className="table-wrap">
            <table className="data-table data-table-compact label-table">
              <thead>
                <tr>
                  <th>Label</th>
                  <th>Monthly budget</th>
                  {readOnly ? null : (
                    <th className="cell-actions">
                      <span className="sr-only">Actions</span>
                    </th>
                  )}
                </tr>
              </thead>
              <tbody>
                {labelData.loading && !labelData.data ? (
                  <tr>
                    <td colSpan={readOnly ? 2 : 3} className="empty">
                      Loading labels…
                    </td>
                  </tr>
                ) : labels.length === 0 ? (
                  <tr>
                    <td colSpan={readOnly ? 2 : 3} className="empty">
                      <EmptyState inline title="No labels">
                        {readOnly
                          ? "This user has no labels."
                          : "Create the first label above."}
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
                      onChanged={changed}
                      onError={setLabelError}
                      readOnly={readOnly}
                    />
                  ))
                )}
              </tbody>
            </table>
          </div>
        </div>

        {labels.length > 0 && !readOnly ? (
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
      </div>
    </details>
  );
}

interface LabelRowProps {
  label: LabelWithCount;
  budgetValue: string;
  onBudgetChange: (value: string) => void;
  onChanged: () => void;
  onError: (message: string) => void;
  readOnly: boolean;
}

function LabelRow({
  label,
  budgetValue,
  onBudgetChange,
  onChanged,
  onError,
  readOnly,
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

  if (readOnly) {
    return (
      <tr>
        <td>{label.name}</td>
        <td>{budgetValue === "" ? "No budget" : budgetValue}</td>
        <td className="cell-actions" />
      </tr>
    );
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
