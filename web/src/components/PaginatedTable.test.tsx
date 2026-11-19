import { createRef } from "react";
import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { PaginatedTable, type PaginatedTableColumn } from "./PaginatedTable";

interface Row {
  id: number;
  name: string;
}

const columns: PaginatedTableColumn<Row>[] = [
  { key: "id", header: "ID", render: (row) => row.id },
  { key: "name", header: "Name", render: (row) => row.name },
];

function baseProps() {
  return {
    ariaLabel: "Items",
    rows: [{ id: 1, name: "Alpha" }] as Row[],
    columns,
    rowKey: (row: Row) => row.id,
    totalCount: 1,
    offset: 0,
    limit: 10,
    summary: <div>Summary</div>,
    empty: <div>No rows</div>,
    wrapRef: createRef<HTMLDivElement>(),
    tableRef: createRef<HTMLTableElement>(),
    pagerRef: createRef<HTMLDivElement>(),
    pageSize: "10",
    pageSizeOptions: [
      { value: "10", label: "10" },
      { value: "20", label: "20" },
    ],
    onPageSizeChange: vi.fn(),
    onOffsetChange: vi.fn(),
  };
}

describe("PaginatedTable", () => {
  it("renders headers, rows, row ids, row classes, summary, and actions", () => {
    const props = baseProps();
    render(
      <PaginatedTable
        {...props}
        rows={[
          { id: 1, name: "Alpha" },
          { id: 2, name: "Beta" },
        ]}
        rowId={(row) => `row-${row.id}`}
        rowClassName={(row) => (row.id === 2 ? "is-active" : undefined)}
        actions={<button type="button">Action</button>}
      />,
    );

    expect(screen.getByRole("table", { name: "Items" })).toBeInTheDocument();
    expect(screen.getByRole("columnheader", { name: "ID" })).toHaveAttribute(
      "scope",
      "col",
    );
    expect(
      screen.getByRole("columnheader", { name: "Name" }),
    ).toBeInTheDocument();
    expect(screen.getByText("Alpha")).toBeInTheDocument();
    expect(screen.getByText("Beta")).toBeInTheDocument();
    expect(document.getElementById("row-1")).toBeInTheDocument();
    expect(document.getElementById("row-2")).toHaveClass("is-active");
    expect(screen.getByText("Summary")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Action" })).toBeInTheDocument();
  });

  it("renders the empty row and hides the row count when there are no rows", () => {
    render(
      <PaginatedTable
        {...baseProps()}
        rows={[]}
        totalCount={0}
        empty={<div>Nothing here</div>}
      />,
    );

    const cell = screen.getByText("Nothing here").closest("td");
    expect(cell).toHaveAttribute("colspan", "2");
    expect(cell).toHaveClass("empty");
    expect(screen.queryByText(/Rows \d/)).not.toBeInTheDocument();
  });

  it("disables Previous on the first page and calls onOffsetChange for Next", () => {
    const onOffsetChange = vi.fn();
    render(
      <PaginatedTable
        {...baseProps()}
        totalCount={25}
        offset={0}
        limit={10}
        onOffsetChange={onOffsetChange}
      />,
    );

    const previous = screen.getByText("Previous");
    expect(previous.tagName).toBe("SPAN");
    expect(previous).toHaveClass("is-disabled");

    fireEvent.click(screen.getByRole("button", { name: "Next" }));
    expect(onOffsetChange).toHaveBeenCalledWith(10);
  });

  it("calls onPageSizeChange when the user changes the page size", () => {
    const onPageSizeChange = vi.fn();
    render(
      <PaginatedTable {...baseProps()} onPageSizeChange={onPageSizeChange} />,
    );

    fireEvent.change(screen.getByLabelText("Rows per page"), {
      target: { value: "20" },
    });
    expect(onPageSizeChange).toHaveBeenCalledWith("20");
  });

  it("renders pagerExtra", () => {
    render(
      <PaginatedTable
        {...baseProps()}
        pagerExtra={<button type="button">Extra</button>}
      />,
    );

    expect(screen.getByRole("button", { name: "Extra" })).toBeInTheDocument();
  });

  it("handles navigation on the middle page", () => {
    const onOffsetChange = vi.fn();
    const rows = Array.from({ length: 10 }, (_, i) => ({
      id: i + 11,
      name: `Row ${i + 11}`,
    }));
    render(
      <PaginatedTable
        {...baseProps()}
        rows={rows}
        totalCount={25}
        offset={10}
        limit={10}
        onOffsetChange={onOffsetChange}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "Previous" }));
    expect(onOffsetChange).toHaveBeenCalledWith(0);

    fireEvent.click(screen.getByRole("button", { name: "Next" }));
    expect(onOffsetChange).toHaveBeenCalledWith(20);
  });

  it("disables Next on the last page", () => {
    const rows = Array.from({ length: 5 }, (_, i) => ({
      id: i + 21,
      name: `Row ${i + 21}`,
    }));
    render(
      <PaginatedTable
        {...baseProps()}
        rows={rows}
        totalCount={25}
        offset={20}
        limit={10}
      />,
    );

    expect(
      screen.queryByRole("button", { name: "Next" }),
    ).not.toBeInTheDocument();
    const next = screen.getByText("Next");
    expect(next.tagName).toBe("SPAN");
    expect(next).toHaveClass("is-disabled");
  });

  it("applies a dynamic cell class", () => {
    const dynamicColumns: PaginatedTableColumn<Row>[] = [
      { key: "id", header: "ID", render: (row) => row.id },
      {
        key: "name",
        header: "Name",
        render: (row) => row.name,
        cellClassName: (row) => (row.id === 1 ? "is-highlighted" : "plain"),
      },
    ];
    render(
      <PaginatedTable
        {...baseProps()}
        rows={[
          { id: 1, name: "Alpha" },
          { id: 2, name: "Beta" },
        ]}
        columns={dynamicColumns}
      />,
    );

    expect(screen.getByText("Alpha").closest("td")).toHaveClass(
      "is-highlighted",
    );
    expect(screen.getByText("Beta").closest("td")).toHaveClass("plain");
  });
});
