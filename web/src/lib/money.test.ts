import { describe, expect, it } from "vitest";
import { formatMinor, parseMoneyInput } from "./money";

describe("formatMinor", () => {
  it("writes two decimal places", () => {
    expect(formatMinor(0)).toBe("0.00");
    expect(formatMinor(5)).toBe("0.05");
    expect(formatMinor(12345)).toBe("123.45");
    expect(formatMinor(-1234)).toBe("-12.34");
    expect(formatMinor(-5)).toBe("-0.05");
  });
});

describe("parseMoneyInput", () => {
  it("accepts zero, one, and two decimals", () => {
    expect(parseMoneyInput("12.34")).toEqual({ ok: true, minor: 1234 });
    expect(parseMoneyInput("12.3")).toEqual({ ok: true, minor: 1230 });
    expect(parseMoneyInput("12")).toEqual({ ok: true, minor: 1200 });
    expect(parseMoneyInput("1.")).toEqual({ ok: true, minor: 100 });
    expect(parseMoneyInput("0.00")).toEqual({ ok: true, minor: 0 });
  });

  it("accepts a sign", () => {
    expect(parseMoneyInput("-12.34")).toEqual({ ok: true, minor: -1234 });
    expect(parseMoneyInput("+1.5")).toEqual({ ok: true, minor: 150 });
  });

  it("rejects invalid values", () => {
    expect(parseMoneyInput("").ok).toBe(false);
    expect(parseMoneyInput("abc").ok).toBe(false);
    expect(parseMoneyInput("1.234").ok).toBe(false);
    expect(parseMoneyInput(".50").ok).toBe(false);
    expect(parseMoneyInput("1.2.3").ok).toBe(false);
  });

  it("round trips with formatMinor", () => {
    const parsed = parseMoneyInput("-1234.56");
    expect(parsed.ok).toBe(true);
    if (parsed.ok) {
      expect(formatMinor(parsed.minor)).toBe("-1234.56");
    }
  });
});
