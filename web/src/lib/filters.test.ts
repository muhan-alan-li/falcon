import { describe, expect, it } from "vitest";
import {
  DEFAULT_FILTERS,
  UNLABELED_FILTER,
  effectiveLimit,
  filtersToSearch,
  hasActiveFilters,
  pageSizeLabel,
  parseFilters,
  toApiQuery,
} from "./filters";

describe("parseFilters", () => {
  it("uses defaults for an empty query", () => {
    expect(parseFilters(new URLSearchParams())).toEqual(DEFAULT_FILTERS);
  });

  it("reads the filter values", () => {
    const filters = parseFilters(
      new URLSearchParams(
        "account_id=2&label_id=3&excluded=true&from=2026-10-01&to=2026-10-31&q=store&sort=amount_asc&page_size=10&select=1",
      ),
    );
    expect(filters).toEqual({
      accountId: "2",
      labelId: "3",
      excluded: "true",
      from: "2026-10-01",
      to: "2026-10-31",
      q: "store",
      sort: "amount_asc",
      pageSize: "10",
      select: true,
    });
  });

  it("ignores an unknown sort and page size", () => {
    const filters = parseFilters(
      new URLSearchParams("sort=bad&page_size=1000&excluded=maybe"),
    );
    expect(filters.sort).toBe("date_desc");
    expect(filters.pageSize).toBe("fit");
    expect(filters.excluded).toBe("");
  });

  it("reads the unlabeled URL value into the label filter", () => {
    expect(parseFilters(new URLSearchParams("unlabeled=1")).labelId).toBe(
      UNLABELED_FILTER,
    );
  });
});

describe("filtersToSearch", () => {
  it("omits default values", () => {
    expect(filtersToSearch(DEFAULT_FILTERS, 0).toString()).toBe("");
  });

  it("writes the active filter and offset", () => {
    const params = filtersToSearch(
      {
        ...DEFAULT_FILTERS,
        q: "store",
        pageSize: "10",
        select: true,
      },
      20,
    );
    expect(params.get("q")).toBe("store");
    expect(params.get("page_size")).toBe("10");
    expect(params.get("select")).toBe("1");
    expect(params.get("offset")).toBe("20");
  });

  it("writes the unlabeled filter as a URL flag", () => {
    const params = filtersToSearch(
      { ...DEFAULT_FILTERS, labelId: UNLABELED_FILTER },
      0,
    );
    expect(params.get("unlabeled")).toBe("1");
    expect(params.get("label_id")).toBeNull();
  });
});

describe("effectiveLimit", () => {
  it("clamps the best fit limit", () => {
    expect(effectiveLimit(DEFAULT_FILTERS, 2)).toBe(5);
    expect(effectiveLimit(DEFAULT_FILTERS, 100)).toBe(50);
    expect(effectiveLimit(DEFAULT_FILTERS, 18)).toBe(18);
  });

  it("uses the selected page size", () => {
    expect(effectiveLimit({ ...DEFAULT_FILTERS, pageSize: "10" }, 18)).toBe(10);
  });
});

describe("toApiQuery", () => {
  it("maps the filter to API parameters", () => {
    const query = toApiQuery(
      {
        ...DEFAULT_FILTERS,
        accountId: "2",
        labelId: "3",
        excluded: "false",
        from: "2026-10-01",
        to: "2026-10-31",
        q: "store",
        sort: "amount_desc",
      },
      40,
      20,
      1,
    );
    expect(query).toEqual({
      user_id: 1,
      account_id: 2,
      label_id: 3,
      excluded: false,
      from: "2026-10-01",
      to: "2026-10-31",
      q: "store",
      sort: "amount_desc",
      limit: 20,
      offset: 40,
    });
  });

  it("maps the unlabeled filter to an API flag", () => {
    const query = toApiQuery(
      { ...DEFAULT_FILTERS, labelId: UNLABELED_FILTER },
      0,
      20,
      1,
    );
    expect(query).toEqual({
      user_id: 1,
      unlabeled: true,
      sort: "date_desc",
      limit: 20,
      offset: 0,
    });
  });

  it("omits empty values", () => {
    expect(toApiQuery(DEFAULT_FILTERS, 0, 20, 1)).toEqual({
      user_id: 1,
      sort: "date_desc",
      limit: 20,
      offset: 0,
    });
  });
});

describe("hasActiveFilters", () => {
  it("detects an active filter", () => {
    expect(hasActiveFilters(DEFAULT_FILTERS)).toBe(false);
    expect(hasActiveFilters({ ...DEFAULT_FILTERS, q: "store" })).toBe(true);
    expect(hasActiveFilters({ ...DEFAULT_FILTERS, sort: "date_asc" })).toBe(
      true,
    );
    expect(hasActiveFilters({ ...DEFAULT_FILTERS, labelId: "3" })).toBe(true);
    expect(
      hasActiveFilters({ ...DEFAULT_FILTERS, labelId: UNLABELED_FILTER }),
    ).toBe(true);
  });
});

describe("pageSizeLabel", () => {
  it("names each mode", () => {
    expect(pageSizeLabel("fit")).toBe("Best fit");
    expect(pageSizeLabel("5")).toBe("5");
    expect(pageSizeLabel("10")).toBe("10");
    expect(pageSizeLabel("20")).toBe("20");
  });
});
