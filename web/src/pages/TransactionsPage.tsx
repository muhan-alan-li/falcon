import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useSearchParams } from "react-router-dom";
import { ApiError, api } from "../api/client";
import { FilterPanel } from "../components/FilterPanel";
import { Notice } from "../components/Notice";
import { PageHead } from "../components/PageHead";
import { TransactionDetailPane } from "../components/TransactionDetailPane";
import { TransactionFormPane } from "../components/TransactionFormPane";
import { TransactionTable } from "../components/TransactionTable";
import { useBestFitLimit } from "../hooks/useBestFitLimit";
import { useDocumentTitle } from "../hooks/useDocumentTitle";
import { useQuery } from "../hooks/useQuery";
import { useSession } from "../hooks/useSession";
import { useUserId } from "../hooks/useUserId";
import { formatTimestamp } from "../lib/period";
import {
  effectiveLimit,
  filtersToSearch,
  parseFilters,
  toApiQuery,
  type PageSizeMode,
  type TransactionFilters,
} from "../lib/filters";

export function TransactionsPage() {
  useDocumentTitle("Transactions");
  const userId = useUserId();
  const session = useSession();
  const readOnly = session !== null && session.user.id !== userId;
  const [params, setParams] = useSearchParams();
  const filters = useMemo(() => parseFilters(params), [params]);
  const offsetRaw = params.get("offset") ?? "";
  const offset = /^\d+$/.test(offsetRaw) ? Number(offsetRaw) : 0;
  const wrapRef = useRef<HTMLDivElement>(null);
  const tableRef = useRef<HTMLTableElement>(null);
  const pagerRef = useRef<HTMLDivElement>(null);
  const [mutationError, setMutationError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [dataVersion, setDataVersion] = useState(0);
  const [newSync, setNewSync] = useState<string | null>(null);
  const [openTransactionId, setOpenTransactionId] = useState<number | null>(
    null,
  );
  const [showNewForm, setShowNewForm] = useState(false);
  const lastSyncRef = useRef<string | null>(null);

  const accounts = useQuery(
    (signal) => api.listAccounts(userId, signal),
    [userId],
  );
  const labels = useQuery((signal) => api.listLabels(userId, signal), [userId]);
  const filterKey = filtersToSearch(filters, offset).toString();

  const fitLimit = useBestFitLimit(
    wrapRef,
    tableRef,
    pagerRef,
    filters.pageSize === "fit",
    dataVersion,
  );
  const limit = effectiveLimit(filters, fitLimit);

  const pageQuery = useQuery(
    (signal) =>
      api.listTransactions(toApiQuery(filters, offset, limit, userId), signal),
    [filterKey, limit, userId],
  );

  const openTransaction =
    openTransactionId === null
      ? null
      : (pageQuery.data?.transactions.find(
          (item) => item.id === openTransactionId,
        ) ?? null);

  useEffect(() => {
    if (pageQuery.data) {
      setDataVersion(pageQuery.data.transactions.length);
    }
  }, [pageQuery.data]);

  useEffect(() => {
    let stopped = false;
    let timer: number | null = null;
    let failures = 0;

    const schedule = () => {
      if (!stopped) {
        timer = window.setTimeout(tick, 60000);
      }
    };

    const tick = async () => {
      if (stopped) {
        return;
      }
      if (document.visibilityState !== "visible") {
        schedule();
        return;
      }
      try {
        const items = await api.listPlaidItems(userId);
        if (stopped) {
          return;
        }
        const newest = items.reduce<string | null>((best, item) => {
          if (!item.last_synced_at) {
            return best;
          }
          return !best || item.last_synced_at > best
            ? item.last_synced_at
            : best;
        }, null);
        if (newest) {
          if (lastSyncRef.current === null) {
            lastSyncRef.current = newest;
          } else if (newest > lastSyncRef.current) {
            setNewSync(newest);
          }
        }
        failures = 0;
      } catch (cause) {
        if (cause instanceof ApiError && cause.code === "plaid_disabled") {
          return;
        }
        failures += 1;
        if (failures >= 5) {
          return;
        }
      }
      schedule();
    };

    schedule();
    return () => {
      stopped = true;
      if (timer !== null) {
        window.clearTimeout(timer);
      }
    };
  }, [userId]);

  useEffect(() => {
    const data = pageQuery.data;
    if (!data) {
      return;
    }
    if (data.total_count === 0) {
      if (offset > 0) {
        setParams(filtersToSearch(filters, 0), { replace: true });
      }
      return;
    }
    if (offset >= data.total_count) {
      const next = Math.floor((data.total_count - 1) / limit) * limit;
      setParams(filtersToSearch(filters, Math.max(0, next)), { replace: true });
    }
  }, [filters, limit, offset, pageQuery.data, setParams]);

  function applyFilters(next: TransactionFilters) {
    setMutationError(null);
    setOpenTransactionId(null);
    setShowNewForm(false);
    setParams(filtersToSearch(next, 0), { replace: true });
  }

  function clearFilters() {
    setMutationError(null);
    setOpenTransactionId(null);
    setShowNewForm(false);
    setParams(new URLSearchParams(), { replace: true });
  }

  function changeOffset(next: number) {
    setOpenTransactionId(null);
    setShowNewForm(false);
    setParams(filtersToSearch(filters, Math.max(0, next)), { replace: true });
  }

  function changePageSize(mode: PageSizeMode) {
    applyFilters({ ...filters, pageSize: mode });
  }

  function toggleSelect() {
    setParams(
      filtersToSearch({ ...filters, select: !filters.select }, offset),
      {
        replace: true,
      },
    );
  }

  const closePane = useCallback(() => setOpenTransactionId(null), []);

  function handleChanged() {
    setMutationError(null);
    pageQuery.reload();
  }

  function handleDeleted() {
    setMutationError(null);
    setOpenTransactionId(null);
    if (
      pageQuery.data &&
      pageQuery.data.transactions.length === 1 &&
      offset > 0
    ) {
      changeOffset(Math.max(0, offset - limit));
      return;
    }
    pageQuery.reload();
  }

  return (
    <>
      <PageHead
        title="Transactions"
        actions={
          readOnly ? undefined : (
            <button
              type="button"
              className="btn btn-primary"
              onClick={() => {
                setOpenTransactionId(null);
                setShowNewForm(true);
              }}
            >
              New transaction
            </button>
          )
        }
      />

      {readOnly ? (
        <Notice kind="ok" title="View only.">
          You can view this user's transactions. You can only edit your own.
        </Notice>
      ) : null}

      <FilterPanel
        filters={filters}
        accounts={accounts.data ?? []}
        labels={labels.data ?? []}
        onApply={applyFilters}
        onClear={clearFilters}
      />

      {newSync ? (
        <Notice kind="ok" title="New transactions.">
          A bank sync finished at {formatTimestamp(newSync)}.{" "}
          <button
            type="button"
            className="link-small"
            onClick={() => {
              lastSyncRef.current = newSync;
              setNewSync(null);
              pageQuery.reload();
            }}
          >
            Reload the list
          </button>
        </Notice>
      ) : null}
      {notice ? <Notice kind="ok">{notice}</Notice> : null}
      {mutationError ? <Notice>{mutationError}</Notice> : null}
      {accounts.error ? <Notice>{accounts.error}</Notice> : null}
      {labels.error ? <Notice>{labels.error}</Notice> : null}
      {pageQuery.error ? <Notice>{pageQuery.error}</Notice> : null}

      {pageQuery.data ? (
        <TransactionTable
          page={pageQuery.data}
          filters={filters}
          labels={labels.data ?? []}
          wrapRef={wrapRef}
          tableRef={tableRef}
          pagerRef={pagerRef}
          onOffsetChange={changeOffset}
          onPageSizeChange={changePageSize}
          onToggleSelect={toggleSelect}
          onChanged={handleChanged}
          onDeleted={handleDeleted}
          onError={setMutationError}
          onNotice={setNotice}
          onOpen={(transaction) => {
            setShowNewForm(false);
            setOpenTransactionId(transaction.id);
          }}
          readOnly={readOnly}
        />
      ) : pageQuery.loading ? (
        <p className="muted">Loading transactions…</p>
      ) : null}
      {openTransaction ? (
        <TransactionDetailPane
          transaction={openTransaction}
          userId={userId}
          accounts={accounts.data ?? []}
          labels={labels.data ?? []}
          readOnly={readOnly}
          onClose={closePane}
          onChanged={handleChanged}
        />
      ) : showNewForm ? (
        <TransactionFormPane
          userId={userId}
          accounts={accounts.data ?? []}
          labels={labels.data ?? []}
          onClose={() => setShowNewForm(false)}
          onSaved={handleChanged}
        />
      ) : null}
    </>
  );
}
