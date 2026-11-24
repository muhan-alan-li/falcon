import { describe, expect, it } from "vitest";
import {
  formatMonthLabel,
  formatMonthShort,
  formatTimestamp,
  monthBounds,
  previousMonth,
} from "./period";

describe("formatMonthLabel", () => {
  it("formats a valid month", () => {
    expect(formatMonthLabel("2026-10")).toBe("October 2026");
  });

  it("keeps an invalid value", () => {
    expect(formatMonthLabel("2026-13")).toBe("2026-13");
    expect(formatMonthLabel("bad")).toBe("bad");
  });
});

describe("formatTimestamp", () => {
  // Fixed-offset zones keep this test stable when a zone database changes a rule.
  it("shows a timestamp in the given time zone", () => {
    expect(formatTimestamp("2026-11-12T20:00:00Z", "UTC")).toBe(
      "2026-11-12 20:00",
    );
    expect(formatTimestamp("2026-11-12T20:00:00Z", "Asia/Tokyo")).toBe(
      "2026-11-13 05:00",
    );
    expect(formatTimestamp("2026-11-12T20:00:00Z", "Asia/Kolkata")).toBe(
      "2026-11-13 01:30",
    );
  });

  it("converts an offset to the given time zone", () => {
    expect(formatTimestamp("2026-11-12T20:00:00-08:00", "UTC")).toBe(
      "2026-11-13 04:00",
    );
  });

  it("reads a timestamp without a designator as UTC", () => {
    expect(formatTimestamp("2026-11-12 20:00:00", "UTC")).toBe(
      "2026-11-12 20:00",
    );
  });

  it("keeps a calendar date", () => {
    expect(formatTimestamp("2026-11-12", "Asia/Tokyo")).toBe("2026-11-12");
  });

  it("keeps an unexpected value", () => {
    expect(formatTimestamp("yesterday")).toBe("yesterday");
  });

  it("uses the browser zone by default", () => {
    expect(formatTimestamp("2026-11-12T20:00:00Z")).toMatch(
      /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}$/,
    );
  });
});

describe("previousMonth", () => {
  it("returns the month before", () => {
    expect(previousMonth("2026-10")).toBe("2026-09");
    expect(previousMonth("2026-01")).toBe("2025-12");
  });

  it("keeps an invalid value", () => {
    expect(previousMonth("bad")).toBe("bad");
  });
});

describe("formatMonthShort", () => {
  it("returns the short month name", () => {
    expect(formatMonthShort("2026-10")).toBe("Oct");
  });
});

describe("monthBounds", () => {
  it("returns the first and last day", () => {
    expect(monthBounds("2026-10")).toEqual({
      from: "2026-10-01",
      to: "2026-10-31",
    });
    expect(monthBounds("2024-02")).toEqual({
      from: "2024-02-01",
      to: "2024-02-29",
    });
  });

  it("returns empty bounds for an invalid value", () => {
    expect(monthBounds("bad")).toEqual({ from: "", to: "" });
  });
});
