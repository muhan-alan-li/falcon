import { useEffect, useState, type FormEvent } from "react";
import type { Account, LabelWithCount } from "../api/types";
import {
  DEFAULT_FILTERS,
  type ExcludedFilter,
  type PendingFilterValue,
  type TransactionFilters,
} from "../lib/filters";

interface FilterPanelProps {
  filters: TransactionFilters;
  accounts: Account[];
  labels: LabelWithCount[];
  onApply: (filters: TransactionFilters) => void;
  onClear: () => void;
}

export function FilterPanel({
  filters,
  accounts,
  labels,
  onApply,
  onClear,
}: FilterPanelProps) {
  const [draft, setDraft] = useState<TransactionFilters>(filters);

  useEffect(() => {
    setDraft(filters);
  }, [filters]);

  function update<K extends keyof TransactionFilters>(
    key: K,
    value: TransactionFilters[K],
  ) {
    setDraft((current) => ({ ...current, [key]: value }));
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    onApply(draft);
  }

  function clear() {
    setDraft(DEFAULT_FILTERS);
    onClear();
  }

  return (
    <form id="filters" method="get" className="panel" onSubmit={submit}>
      <div className="filter-grid">
        <label className="field field-wide">
          <span className="field-label">Search</span>
          <input
            type="search"
            name="q"
            value={draft.q}
            onChange={(event) => update("q", event.target.value)}
            className="input"
            placeholder="Payee or memo"
          />
        </label>
        <label className="field">
          <span className="field-label">Sort</span>
          <select
            name="sort"
            value={draft.sort}
            onChange={(event) =>
              update("sort", event.target.value as TransactionFilters["sort"])
            }
            className="select"
          >
            <option value="date_desc">Newest first</option>
            <option value="date_asc">Oldest first</option>
            <option value="amount_desc">Amount, high to low</option>
            <option value="amount_asc">Amount, low to high</option>
          </select>
        </label>
        <label className="check-field">
          <input
            type="checkbox"
            name="unlabeled"
            value="1"
            checked={draft.unlabeled}
            onChange={(event) => update("unlabeled", event.target.checked)}
            className="checkbox"
          />
          Unlabeled only
        </label>
        <div className="filter-actions">
          <button type="submit" className="btn btn-secondary">
            Apply
          </button>
          <button type="button" className="link-small" onClick={clear}>
            Clear
          </button>
        </div>
      </div>
      <details className="filter-more">
        <summary>More filters</summary>
        <div className="filter-grid filter-grid-more">
          <label className="field">
            <span className="field-label">Account</span>
            <select
              name="account_id"
              value={draft.accountId}
              onChange={(event) => update("accountId", event.target.value)}
              className="select"
            >
              <option value="">All accounts</option>
              {accounts.map((account) => (
                <option key={account.id} value={account.id}>
                  {account.name}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            <span className="field-label">Label</span>
            <select
              name="label_id"
              value={draft.labelId}
              onChange={(event) => update("labelId", event.target.value)}
              className="select"
            >
              <option value="">All labels</option>
              {labels.map((label) => (
                <option key={label.id} value={label.id}>
                  {label.name}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            <span className="field-label">Excluded</span>
            <select
              name="excluded"
              value={draft.excluded}
              onChange={(event) =>
                update("excluded", event.target.value as ExcludedFilter)
              }
              className="select"
            >
              <option value="">All</option>
              <option value="false">Included</option>
              <option value="true">Excluded</option>
            </select>
          </label>
          <label className="field">
            <span className="field-label">Pending</span>
            <select
              name="pending"
              value={draft.pending}
              onChange={(event) =>
                update("pending", event.target.value as PendingFilterValue)
              }
              className="select"
            >
              <option value="all">All</option>
              <option value="posted">Posted</option>
              <option value="pending">Pending</option>
            </select>
          </label>
          <label className="check-field">
            <input
              type="checkbox"
              name="needs_review"
              value="1"
              checked={draft.needsReview}
              onChange={(event) => update("needsReview", event.target.checked)}
              className="checkbox"
            />
            Needs review
          </label>
          <label className="field">
            <span className="field-label">From</span>
            <input
              type="date"
              name="from"
              value={draft.from}
              onChange={(event) => update("from", event.target.value)}
              className="input"
            />
          </label>
          <label className="field">
            <span className="field-label">To</span>
            <input
              type="date"
              name="to"
              value={draft.to}
              onChange={(event) => update("to", event.target.value)}
              className="input"
            />
          </label>
        </div>
      </details>
    </form>
  );
}
