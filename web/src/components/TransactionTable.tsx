import { useEffect, useState, type RefObject } from "react";
import { api, apiErrorMessage } from "../api/client";
import type {
  LabelWithCount,
  Transaction,
  TransactionPage,
} from "../api/types";
import type { PageSizeMode, TransactionFilters } from "../lib/filters";
import { pageSizeLabel } from "../lib/filters";
import { formatMinor, parseMoneyInput } from "../lib/money";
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
  onNotice: (message: string) => void;
  onOpen: (transaction: Transaction) => void;
  readOnly?: boolean;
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
  onNotice,
  onOpen,
  readOnly = false,
}: TransactionTableProps) {
  const [selected, setSelected] = useState<Set<number>>(new Set());
  const [busyId, setBusyId] = useState<number | null>(null);
  const [bulkBusy, setBulkBusy] = useState(false);
  const [resolveAmounts, setResolveAmounts] = useState<Record<number, string>>(
    {},
  );
  const [resolveBusyId, setResolveBusyId] = useState<number | null>(null);

  useEffect(() => {
    setSelected(new Set());
  }, [page.offset, page.limit, page.transactions, filters.select]);

  useEffect(() => {
    setResolveAmounts((current) => {
      const next: Record<number, string> = {};
      for (const transaction of page.transactions) {
        if (transaction.needs_review) {
          next[transaction.id] = current[transaction.id] ?? "";
        }
      }
      return next;
    });
  }, [page.transactions]);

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
    setSelected(
      new Set(page.transactions.map((transaction) => transaction.id)),
    );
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

  async function generateSelected() {
    if (selected.size === 0) {
      return;
    }
    setBulkBusy(true);
    try {
      await api.generateLabels([...selected]);
      setSelected(new Set());
      onNotice("Label generation queued.");
    } catch (cause) {
      onError(apiErrorMessage(cause));
    } finally {
      setBulkBusy(false);
    }
  }

  async function resolveTransaction(transaction: Transaction) {
    const raw = (resolveAmounts[transaction.id] ?? "").trim();
    const parsed = parseMoneyInput(raw);
    if (!parsed.ok) {
      onError(parsed.error);
      return;
    }
    setResolveBusyId(transaction.id);
    try {
      await api.resolvePlaidTransaction(
        transaction.id,
        parsed.minor,
        transaction.fx_rate || "",
      );
      onChanged();
    } catch (cause) {
      onError(apiErrorMessage(cause));
    } finally {
      setResolveBusyId(null);
    }
  }

  const pageSizeOptions: PageSizeOption[] = (
    ["fit", "5", "10", "20"] as const
  ).map((mode) => ({
    value: mode,
    label: pageSizeLabel(mode),
  }));

  const columns: PaginatedTableColumn<Transaction>[] = [
    ...(filters.select && !readOnly
      ? [
          {
            key: "select",
            headerClassName: "cell-check",
            header: (
              <label className="checkbox-hit">
                <input
                  type="checkbox"
                  className="checkbox"
                  checked={allSelected}
                  onChange={toggleAll}
                  aria-label="Select all"
                />
              </label>
            ),
            cellClassName: "cell-check",
            render: (transaction) => (
              <label className="checkbox-hit">
                <input
                  type="checkbox"
                  name="ids"
                  value={transaction.id}
                  checked={selected.has(transaction.id)}
                  onChange={() => toggleOne(transaction.id)}
                  className="checkbox"
                  aria-label={`Select ${transaction.payee}`}
                />
              </label>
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
      render: (transaction) => {
        const hasOriginal =
          transaction.original_currency !== "" &&
          transaction.original_amount_minor !== null;
        return (
          <>
            <div className="payee-line">
              <button
                type="button"
                className="payee-link payee-button"
                onClick={() => onOpen(transaction)}
                aria-label={`Open ${transaction.payee}`}
              >
                {transaction.payee}
              </button>
              {transaction.pending ? (
                <span className="chip">Pending</span>
              ) : null}
            </div>
            {transaction.memo ? (
              <span className="row-sub">{transaction.memo}</span>
            ) : null}
            {hasOriginal ? (
              <span className="row-sub">
                Original:{" "}
                {formatMinor(transaction.original_amount_minor as number)}{" "}
                {transaction.original_currency}
              </span>
            ) : null}
            {transaction.needs_review ? (
              <div className="review-row">
                {transaction.review_reason ? (
                  <span className="row-sub text-danger">
                    {transaction.review_reason}
                  </span>
                ) : null}
                {readOnly ? null : (
                  <div className="review-actions">
                    <label
                      className="sr-only"
                      htmlFor={`resolve-${transaction.id}`}
                    >
                      CAD amount for {transaction.payee}
                    </label>
                    <input
                      id={`resolve-${transaction.id}`}
                      type="text"
                      inputMode="decimal"
                      className="input input-compact review-input"
                      placeholder="CAD amount"
                      value={resolveAmounts[transaction.id] ?? ""}
                      onChange={(event) => {
                        const value = event.target.value;
                        setResolveAmounts((current) => ({
                          ...current,
                          [transaction.id]: value,
                        }));
                      }}
                    />
                    <button
                      type="button"
                      className="btn btn-secondary btn-xs"
                      disabled={resolveBusyId === transaction.id}
                      onClick={() => {
                        void resolveTransaction(transaction);
                      }}
                    >
                      {resolveBusyId === transaction.id ? "Saving…" : "Resolve"}
                    </button>
                  </div>
                )}
              </div>
            ) : null}
          </>
        );
      },
    },
    {
      key: "amount",
      header: "Amount",
      headerClassName: "cell-amount",
      cellClassName: (transaction) =>
        "cell-amount amount" +
        (transaction.amount_minor > 0 ? " is-positive" : ""),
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
      render: (transaction) =>
        readOnly ? (
          <span>{transaction.label_name ?? "No label"}</span>
        ) : (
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
      render: (transaction) =>
        readOnly ? null : (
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
            <button
              type="button"
              className="link-small"
              onClick={() => onOpen(transaction)}
            >
              Edit
            </button>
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
        <p className="muted">
          Showing {page.transactions.length} of {page.total_count} transactions
        </p>
      }
      actions={
        readOnly ? undefined : (
          <button
            type="button"
            className="btn btn-secondary btn-sm"
            onClick={onToggleSelect}
          >
            {filters.select ? "Cancel select" : "Select"}
          </button>
        )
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
        filters.select && !readOnly ? (
          <>
            <button
              type="button"
              className="btn btn-secondary btn-sm"
              onClick={() => {
                void generateSelected();
              }}
              disabled={bulkBusy || selected.size === 0}
            >
              Generate labels
            </button>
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
          </>
        ) : undefined
      }
    />
  );
}
