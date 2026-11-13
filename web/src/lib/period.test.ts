import { describe, expect, it } from "vitest";
import { formatMonthLabel, formatTimestamp } from "./period";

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
  it("shows the UTC date and time", () => {
    expect(formatTimestamp("2026-11-12T20:00:00Z")).toBe("2026-11-12 20:00");
  });

  it("keeps an unexpected value", () => {
    expect(formatTimestamp("yesterday")).toBe("yesterday");
  });
});
