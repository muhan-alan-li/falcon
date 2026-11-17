import { useEffect, useMemo, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { api } from "../api/client";
import { FilterPanel } from "../components/FilterPanel";
import { Notice } from "../components/Notice";
import { PageHead } from "../components/PageHead";
import { TransactionTable } from "../components/TransactionTable";
import { useBestFitLimit } from "../hooks/useBestFitLimit";
import { useDocumentTitle } from "../hooks/useDocumentTitle";
import { useQuery } from "../hooks/useQuery";
import { useSpaceId } from "../hooks/useSpaceId";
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
  const spaceId = useSpaceId();
  const [params, setParams] = useSearchParams();
  const filters = useMemo(() => parseFilters(params), [params]);
  const offsetRaw = params.get("offset") ?? "";
  const offset = /^\d+$/.test(offsetRaw) ? Number(offsetRaw) : 0;
  const wrapRef = useRef<HTMLDivElement>(null);
  const tableRef = useRef<HTMLTableElement>(null);
  const pagerRef = useRef<HTMLDivElement>(null);
  const [mutationError, setMutationError] = useState<string | null>(null);
  const [dataVersion, setDataVersion] = useState(0);

  const accounts = useQuery(
    (signal) => api.listAccounts(spaceId, signal),
    [spaceId],
  );
  const labels = useQuery(
    (signal) => api.listLabels(spaceId, signal),
    [spaceId],
  );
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
      api.listTransactions(toApiQuery(filters, offset, limit, spaceId), signal),
    [filterKey, limit, spaceId],
  );

  useEffect(() => {
    if (pageQuery.data) {
      setDataVersion(pageQuery.data.transactions.length);
    }
  }, [pageQuery.data]);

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
    setParams(filtersToSearch(next, 0), { replace: true });
  }

  function clearFilters() {
    setMutationError(null);
    setParams(new URLSearchParams(), { replace: true });
  }

  function changeOffset(next: number) {
    setParams(filtersToSearch(filters, Math.max(0, next)), { replace: true });
  }

  function changePageSize(mode: PageSizeMode) {
    applyFilters({ ...filters, pageSize: mode });
  }

  function toggleSelect() {
    setParams(filtersToSearch({ ...filters, select: !filters.select }, offset), {
      replace: true,
    });
  }

  function handleChanged() {
    setMutationError(null);
    pageQuery.reload();
  }

  function handleDeleted() {
    setMutationError(null);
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
          <Link to={`/s/${spaceId}/transactions/new`} className="btn btn-primary">
            New transaction
          </Link>
        }
      />

      <FilterPanel
        filters={filters}
        accounts={accounts.data ?? []}
        labels={labels.data ?? []}
        onApply={applyFilters}
        onClear={clearFilters}
      />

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
        />
      ) : pageQuery.loading ? (
        <p className="muted">Loading transactions…</p>
      ) : null}
    </>
  );
}
