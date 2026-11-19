import type { ReactNode, RefObject } from "react";

export interface PaginatedTableColumn<T> {
  key: string;
  header: ReactNode;
  headerClassName?: string;
  cellClassName?: string | ((row: T) => string);
  render: (row: T) => ReactNode;
}

export interface PageSizeOption {
  value: string;
  label: string;
}

export interface PaginatedTableProps<T> {
  id?: string;
  ariaLabel: string;
  rows: T[];
  columns: PaginatedTableColumn<T>[];
  rowKey: (row: T) => string | number;
  rowId?: (row: T) => string;
  rowClassName?: (row: T) => string | undefined;
  totalCount: number;
  offset: number;
  limit: number;
  summary: ReactNode;
  actions?: ReactNode;
  empty: ReactNode;
  tableClassName?: string;
  wrapRef: RefObject<HTMLDivElement | null>;
  tableRef: RefObject<HTMLTableElement | null>;
  pagerRef: RefObject<HTMLDivElement | null>;
  pageSize: string;
  pageSizeOptions: PageSizeOption[];
  onPageSizeChange: (value: string) => void;
  onOffsetChange: (offset: number) => void;
  pagerExtra?: ReactNode;
}

export function PaginatedTable<T>({
  id,
  ariaLabel,
  rows,
  columns,
  rowKey,
  rowId,
  rowClassName,
  totalCount,
  offset,
  limit,
  summary,
  actions,
  empty,
  tableClassName,
  wrapRef,
  tableRef,
  pagerRef,
  pageSize,
  pageSizeOptions,
  onPageSizeChange,
  onOffsetChange,
  pagerExtra,
}: PaginatedTableProps<T>) {
  const hasPrevious = offset > 0;
  const hasNext = offset + rows.length < totalCount;
  const firstRow = offset + 1;
  const lastRow = offset + rows.length;

  return (
    <div id={id}>
      <div className="result-bar">
        <div>{summary}</div>
        {actions}
      </div>

      <div className="table-card">
        <div className="table-wrap" ref={wrapRef}>
          <table
            className={
              tableClassName ? `data-table ${tableClassName}` : "data-table"
            }
            ref={tableRef}
            aria-label={ariaLabel}
          >
            <thead>
              <tr>
                {columns.map((column) => (
                  <th
                    key={column.key}
                    scope="col"
                    className={column.headerClassName}
                  >
                    {column.header}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.length === 0 ? (
                <tr>
                  <td colSpan={columns.length} className="empty">
                    {empty}
                  </td>
                </tr>
              ) : (
                rows.map((row) => (
                  <tr
                    key={rowKey(row)}
                    id={rowId ? rowId(row) : undefined}
                    className={rowClassName ? rowClassName(row) : undefined}
                  >
                    {columns.map((column) => {
                      const cellClassName =
                        typeof column.cellClassName === "function"
                          ? column.cellClassName(row)
                          : column.cellClassName;
                      return (
                        <td key={column.key} className={cellClassName}>
                          {column.render(row)}
                        </td>
                      );
                    })}
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>

      <div className="pager" ref={pagerRef}>
        {hasPrevious ? (
          <button
            type="button"
            className="btn btn-secondary btn-sm"
            onClick={() => onOffsetChange(Math.max(0, offset - limit))}
          >
            Previous
          </button>
        ) : (
          <span className="btn btn-secondary btn-sm is-disabled">Previous</span>
        )}
        {hasNext ? (
          <button
            type="button"
            className="btn btn-secondary btn-sm"
            onClick={() => onOffsetChange(offset + limit)}
          >
            Next
          </button>
        ) : (
          <span className="btn btn-secondary btn-sm is-disabled">Next</span>
        )}
        {rows.length > 0 ? (
          <span className="pager-count">
            Rows {firstRow}–{lastRow} of {totalCount}
          </span>
        ) : null}
        <label className="pager-size">
          <span className="field-label">Rows</span>
          <select
            name="page_size"
            className="select select-compact"
            aria-label="Rows per page"
            value={pageSize}
            onChange={(event) => onPageSizeChange(event.target.value)}
          >
            {pageSizeOptions.map((option) => (
              <option key={option.value} value={option.value}>
                {option.label}
              </option>
            ))}
          </select>
        </label>
        {pagerExtra}
      </div>
    </div>
  );
}
