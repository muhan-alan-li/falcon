import { useEffect, useRef, useState, type FormEvent } from "react";
import { api, apiErrorMessage } from "../api/client";
import type { LabelKind, LabelWithCount } from "../api/types";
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

interface LabelRowState {
  key: string;
  id: number | null;
  name: string;
  budget: string;
  kind: LabelKind;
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

  const [kind, setKind] = useState<LabelKind>("out");
  const [rows, setRows] = useState<LabelRowState[]>([]);
  const [formError, setFormError] = useState<string | null>(null);
  const [formSaved, setFormSaved] = useState(false);
  const [saving, setSaving] = useState(false);
  const newKey = useRef(0);

  useEffect(() => {
    const data = labelData.data;
    if (!data) {
      return;
    }
    const existing = data.labels
      .filter((label) => (label.kind ?? "out") === kind)
      .map((label) => {
        const amount = data.budgets.get(label.id);
        return {
          key: String(label.id),
          id: label.id,
          name: label.name,
          budget: amount === undefined ? "" : formatMinor(amount),
          kind: label.kind ?? "out",
        };
      });
    setRows((current) => [
      ...existing,
      ...current.filter((row) => row.id === null && row.kind === kind),
    ]);
  }, [labelData.data, kind]);

  function changed() {
    labelData.reload();
    onChanged?.();
  }

  function addNewRow() {
    newKey.current += 1;
    setRows((current) => [
      ...current,
      { key: `new-${newKey.current}`, id: null, name: "", budget: "", kind },
    ]);
  }

  function updateRow(key: string, field: "name" | "budget", value: string) {
    setRows((current) =>
      current.map((row) =>
        row.key === key ? { ...row, [field]: value } : row,
      ),
    );
  }

  async function saveTable(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = labelData.data;
    if (!data) {
      return;
    }
    setFormError(null);
    setFormSaved(false);

    const originals = new Map(
      data.labels.map((label) => [label.id, label.name]),
    );
    const items: Array<{
      id: number | null;
      name: string;
      amount: number | null;
    }> = [];

    for (const row of rows) {
      const name = row.name.trim();
      if (row.id === null && name === "") {
        continue;
      }
      if (name === "") {
        setFormError("A label name is required.");
        return;
      }
      let amount: number | null = null;
      if (kind === "out") {
        const raw = row.budget.trim();
        if (raw !== "") {
          const parsed = parseMoneyInput(raw);
          if (!parsed.ok) {
            setFormError(`${name}: ${parsed.error}`);
            return;
          }
          if (parsed.minor < 0) {
            setFormError(`${name}: amount must not be negative`);
            return;
          }
          amount = parsed.minor;
        }
      }
      items.push({ id: row.id, name, amount });
    }

    setSaving(true);
    try {
      await Promise.all(
        items.map(async (item) => {
          let id = item.id;
          if (id === null) {
            const created = await api.createLabel(item.name, userId, kind);
            id = created.id;
          } else if (originals.get(id) !== item.name) {
            await api.renameLabel(id, item.name);
          }
          const previous = id === null ? undefined : data.budgets.get(id);
          if (item.amount === null && previous !== undefined) {
            await api.deleteBudget(id);
          } else if (item.amount !== null && item.amount !== previous) {
            await api.setBudget(id, item.amount);
          }
        }),
      );
      setRows((current) => current.filter((row) => row.id !== null));
      setFormSaved(true);
      changed();
    } catch (cause) {
      setFormError(apiErrorMessage(cause));
    } finally {
      setSaving(false);
    }
  }

  function removeRow(key: string, id: number | null) {
    if (id === null) {
      setRows((current) => current.filter((row) => row.key !== key));
      return;
    }
    void removeLabel(id);
  }

  async function removeLabel(id: number) {
    if (!window.confirm("Delete this label? The transactions stay.")) {
      return;
    }
    try {
      await api.deleteLabel(id);
      changed();
    } catch (cause) {
      setFormError(apiErrorMessage(cause));
    }
  }

  return (
    <details className="panel setup-panel labels-panel">
      <summary className="labels-summary">
        <h2 className="section-title">Labels and budgets</h2>
        {labelData.data ? (
          <span className="labels-summary-meta">
            {labelData.data.labels.length} labels
          </span>
        ) : null}
      </summary>

      <div className="labels-body">
        {readOnly ? (
          <Notice kind="ok" title="View only.">
            You can view these labels and budgets. You can only edit your own.
          </Notice>
        ) : null}
        {formSaved ? (
          <Notice kind="ok">Labels and budgets updated.</Notice>
        ) : null}
        {formError ? <Notice>{formError}</Notice> : null}
        {labelData.error ? <Notice>{labelData.error}</Notice> : null}

        {readOnly ? null : <form id="labels-form" onSubmit={saveTable} />}
        <div
          className="label-kind-switch"
          role="tablist"
          aria-label="Label direction"
        >
          <button
            type="button"
            role="tab"
            aria-selected={kind === "out"}
            className={kind === "out" ? "kind-tab is-active" : "kind-tab"}
            onClick={() => setKind("out")}
          >
            Money out labels
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={kind === "in"}
            className={kind === "in" ? "kind-tab is-active" : "kind-tab"}
            onClick={() => setKind("in")}
          >
            Money in labels
          </button>
        </div>
        <div className="table-card">
          <div className="table-wrap">
            <table className="data-table data-table-compact label-table">
              <thead>
                <tr>
                  <th>Label</th>
                  {kind === "out" ? (
                    <th>
                      <span className="th-long">Monthly budget</span>
                      <span className="th-short">Budget</span>
                    </th>
                  ) : null}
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
                    <td
                      colSpan={
                        readOnly
                          ? kind === "out"
                            ? 2
                            : 1
                          : kind === "out"
                            ? 3
                            : 2
                      }
                      className="empty"
                    >
                      Loading labels…
                    </td>
                  </tr>
                ) : (
                  rows.map((row) => (
                    <LabelRow
                      key={row.key}
                      row={row}
                      onNameChange={(value) =>
                        updateRow(row.key, "name", value)
                      }
                      onBudgetChange={(value) =>
                        updateRow(row.key, "budget", value)
                      }
                      onDelete={() => removeRow(row.key, row.id)}
                      readOnly={readOnly}
                      showBudget={kind === "out"}
                    />
                  ))
                )}
              </tbody>
            </table>
          </div>
        </div>

        {readOnly ? null : (
          <div className="form-actions setup-actions">
            <button
              type="button"
              className="btn btn-secondary btn-sm"
              onClick={addNewRow}
            >
              Add new label
            </button>
            <button
              type="submit"
              form="labels-form"
              className="btn btn-primary btn-sm"
              disabled={saving}
            >
              {saving ? "Saving…" : "Save"}
            </button>
          </div>
        )}
      </div>
    </details>
  );
}

interface LabelRowProps {
  row: LabelRowState;
  onNameChange: (value: string) => void;
  onBudgetChange: (value: string) => void;
  onDelete: () => void;
  readOnly: boolean;
  showBudget: boolean;
}

function LabelRow({
  row,
  onNameChange,
  onBudgetChange,
  onDelete,
  readOnly,
  showBudget,
}: LabelRowProps) {
  if (readOnly) {
    return (
      <tr>
        <td>{row.name}</td>
        {showBudget ? (
          <td>{row.budget === "" ? "No budget" : row.budget}</td>
        ) : null}
        <td className="cell-actions" />
      </tr>
    );
  }

  return (
    <tr>
      <td>
        <div className="table-name-form">
          <input
            type="text"
            value={row.name}
            onChange={(event) => onNameChange(event.target.value)}
            required={row.id !== null}
            maxLength={60}
            className="input input-compact"
            aria-label={row.id === null ? "New label name" : "Label name"}
            placeholder={row.id === null ? "New label" : undefined}
            form="labels-form"
          />
        </div>
      </td>
      {showBudget ? (
        <td>
          <input
            type="text"
            value={row.budget}
            onChange={(event) => onBudgetChange(event.target.value)}
            form="labels-form"
            inputMode="decimal"
            placeholder="0.00"
            className="input input-compact"
            aria-label={
              row.id === null
                ? "Monthly budget for new label"
                : `Monthly budget for ${row.name}`
            }
          />
        </td>
      ) : null}
      <td className="cell-actions">
        <div className="row-actions">
          <button
            type="button"
            className="link-small text-danger icon-delete"
            aria-label="Delete"
            title="Delete"
            onClick={onDelete}
          >
            ×
          </button>
        </div>
      </td>
    </tr>
  );
}
