import { useEffect, useState, type RefObject } from "react";
import { Link } from "react-router-dom";
import { api, apiErrorMessage } from "../api/client";
import type { LabelWithCount, Transaction, TransactionPage } from "../api/types";
import type { PageSizeMode, TransactionFilters } from "../lib/filters";
import { pageSizeLabel } from "../lib/filters";
import { formatMinor } from "../lib/money";
import { EmptyState } from "./EmptyState";
import {
  PaginatedTable,
  type PageSizeOption,
  type PaginatedTableColumn,
} from "./PaginatedTable";

interface TransactionTableProps {
  page: TransactionPage;
  filters: TransactionFilters;
  labels: LabelWithCount[];
  wrapRef: RefObject<HTMLDivElement | null>;
  tableRef: RefObject<HTMLTableElement | null>;
  pagerRef: RefObject<HTMLDivElement | null>;
  onOffsetChange: (offset: number) => void;
  onPageSizeChange: (mode: PageSizeMode) => void;
  onToggleSelect: () => void;
  onChanged: () => void;
  onDeleted: () => void;
  onError: (message: string) => void;
}

export function TransactionTable({
  page,
  filters,
  labels,
  wrapRef,
  tableRef,
  pagerRef,
  onOffsetChange,
  onPageSizeChange,
  onToggleSelect,
  onChanged,
  onDeleted,
  onError,
}: TransactionTableProps) {
  const [selected, setSelected] = useState<Set<number>>(new Set());
  const [busyId, setBusyId] = useState<number | null>(null);
  const [bulkBusy, setBulkBusy] = useState(false);

  useEffect(() => {
    setSelected(new Set());
  }, [page.offset, page.limit, page.transactions, filters.select]);

  const allSelected =
    page.transactions.length > 0 &&
    page.transactions.every((transaction) => selected.has(transaction.id));

  function toggleOne(id: number) {
    setSelected((current) => {
      const next = new Set(current);
      if (next.has(id)) {
        next.delete(id);
      } else {
        next.add(id);
      }
      return next;
    });
  }

  function toggleAll() {
    if (allSelected) {
      setSelected(new Set());
      return;
    }
    setSelected(new Set(page.transactions.map((transaction) => transaction.id)));
  }

  async function setLabel(transaction: Transaction, value: string) {
    setBusyId(transaction.id);
    try {
      await api.updateTransaction(transaction.id, {
        label_id: value === "" ? null : Number(value),
      });
      onChanged();
    } catch (cause) {
      onError(apiErrorMessage(cause));
    } finally {
      setBusyId(null);
    }
  }

  async function toggleExclude(transaction: Transaction) {
    setBusyId(transaction.id);
    try {
      await api.updateTransaction(transaction.id, {
        excluded: !transaction.excluded,
      });
      onChanged();
    } catch (cause) {
      onError(apiErrorMessage(cause));
    } finally {
      setBusyId(null);
    }
  }

  async function deleteOne(transaction: Transaction) {
    if (!window.confirm("Delete this transaction?")) {
      return;
    }
    setBusyId(transaction.id);
    try {
      await api.deleteTransaction(transaction.id);
      onDeleted();
    } catch (cause) {
      onError(apiErrorMessage(cause));
    } finally {
      setBusyId(null);
    }
  }

  async function deleteSelected() {
    if (selected.size === 0) {
      return;
    }
    if (!window.confirm("Delete the selected transactions?")) {
      return;
    }
    setBulkBusy(true);
    try {
      await api.bulkDeleteTransactions([...selected]);
      setSelected(new Set());
      onDeleted();
    } catch (cause) {
      onError(apiErrorMessage(cause));
    } finally {
      setBulkBusy(false);
    }
  }

  const pageSizeOptions: PageSizeOption[] = (["fit", "5", "10", "20"] as const).map(
    (mode) => ({
      value: mode,
      label: pageSizeLabel(mode),
    }),
  );

  const columns: PaginatedTableColumn<Transaction>[] = [
    ...(filters.select
      ? [
          {
            key: "select",
            headerClassName: "cell-check",
            header: (
              <input
                type="checkbox"
                className="checkbox"
                checked={allSelected}
                onChange={toggleAll}
                aria-label="Select all"
              />
            ),
            cellClassName: "cell-check",
            render: (transaction) => (
              <input
                type="checkbox"
                name="ids"
                value={transaction.id}
                checked={selected.has(transaction.id)}
                onChange={() => toggleOne(transaction.id)}
                className="checkbox"
                aria-label={`Select ${transaction.payee}`}
              />
            ),
          } satisfies PaginatedTableColumn<Transaction>,
        ]
      : []),
    {
      key: "date",
      header: "Date",
      cellClassName: "cell-date",
      render: (transaction) => transaction.posted_on,
    },
    {
      key: "payee",
      header: "Payee",
      cellClassName: "cell-payee",
      render: (transaction) => (
        <>
          <Link to={`/transactions/${transaction.id}/edit`} className="payee-link">
            {transaction.payee}
          </Link>
          {transaction.memo ? <span className="row-sub">{transaction.memo}</span> : null}
        </>
      ),
    },
    {
      key: "amount",
      header: "Amount",
      headerClassName: "cell-amount",
      cellClassName: (transaction) =>
        "cell-amount amount" + (transaction.amount_minor > 0 ? " is-positive" : ""),
      render: (transaction) => formatMinor(transaction.amount_minor),
    },
    {
      key: "account",
      header: "Account",
      headerClassName: "col-account",
      cellClassName: "col-account",
      render: (transaction) => transaction.account_name,
    },
    {
      key: "label",
      header: "Label",
      cellClassName: "cell-label",
      render: (transaction) => (
        <select
          name="label_id"
          aria-label={`Label for ${transaction.payee}`}
          className="select select-compact"
          value={transaction.label_id ?? ""}
          onChange={(event) => {
            void setLabel(transaction, event.target.value);
          }}
          disabled={busyId === transaction.id}
        >
          <option value="">No label</option>
          {labels.map((label) => (
            <option key={label.id} value={label.id}>
              {label.name}
            </option>
          ))}
        </select>
      ),
    },
    {
      key: "actions",
      header: <span className="sr-only">Actions</span>,
      headerClassName: "cell-actions",
      cellClassName: "cell-actions",
      render: (transaction) => (
        <div className="row-actions">
          <button
            type="button"
            className="link-small"
            onClick={() => {
              void toggleExclude(transaction);
            }}
            disabled={busyId === transaction.id}
          >
            {transaction.excluded ? "Include" : "Exclude"}
          </button>
          <Link to={`/transactions/${transaction.id}/edit`} className="link-small">
            Edit
          </Link>
          <button
            type="button"
            className="link-small text-danger"
            onClick={() => {
              void deleteOne(transaction);
            }}
            disabled={busyId === transaction.id}
          >
            Delete
          </button>
        </div>
      ),
    },
  ];

  return (
    <PaginatedTable
      id="table-region"
      ariaLabel="Transactions"
      rows={page.transactions}
      columns={columns}
      rowKey={(transaction) => transaction.id}
      rowId={(transaction) => `tx-${transaction.id}`}
      rowClassName={(transaction) =>
        transaction.excluded ? "row-excluded" : undefined
      }
      totalCount={page.total_count}
      offset={page.offset}
      limit={page.limit}
      summary={
        <>
          <p className="muted">
            Showing {page.transactions.length} of {page.total_count} transactions
          </p>
          <div className="result-total">
            <span className="field-label">Total</span>
            <strong>{formatMinor(page.total_minor)}</strong>
          </div>
        </>
      }
      actions={
        <button type="button" className="btn btn-secondary btn-sm" onClick={onToggleSelect}>
          {filters.select ? "Cancel select" : "Select"}
        </button>
      }
      empty={
        <EmptyState inline title="No matches">
          No transactions match this filter.
        </EmptyState>
      }
      tableClassName="txn-table"
      wrapRef={wrapRef}
      tableRef={tableRef}
      pagerRef={pagerRef}
      pageSize={filters.pageSize}
      pageSizeOptions={pageSizeOptions}
      onPageSizeChange={(value) => onPageSizeChange(value as PageSizeMode)}
      onOffsetChange={onOffsetChange}
      pagerExtra={
        filters.select ? (
          <button
            type="button"
            className="btn btn-danger btn-sm"
            onClick={() => {
              void deleteSelected();
            }}
            disabled={bulkBusy || selected.size === 0}
          >
            Delete selected
          </button>
        ) : undefined
      }
    />
  );
}

