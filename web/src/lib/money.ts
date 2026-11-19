export type MoneyParseResult =
  { ok: true; minor: number } | { ok: false; error: string };

export function formatMinor(amount: number): string {
  const negative = amount < 0;
  const absolute = Math.abs(Math.trunc(amount));
  const whole = Math.trunc(absolute / 100);
  const fraction = absolute % 100;
  return `${negative ? "-" : ""}${whole}.${String(fraction).padStart(2, "0")}`;
}

export function parseMoneyInput(value: string): MoneyParseResult {
  let text = value.trim();
  if (text === "") {
    return { ok: false, error: "amount is empty" };
  }
  let negative = false;
  if (text.startsWith("-")) {
    negative = true;
    text = text.slice(1);
  } else if (text.startsWith("+")) {
    text = text.slice(1);
  }
  const parts = text.split(".");
  if (parts.length > 2 || parts[0] === undefined || parts[0] === "") {
    return { ok: false, error: `amount "${value.trim()}" is not valid` };
  }
  if (!/^\d+$/.test(parts[0])) {
    return { ok: false, error: `amount "${value.trim()}" is not a number` };
  }
  const whole = Number(parts[0]);
  let fraction = 0;
  if (parts.length === 2) {
    const decimals = parts[1] ?? "";
    if (decimals.length > 2) {
      return {
        ok: false,
        error: `amount "${value.trim()}" has more than two decimals`,
      };
    }
    if (decimals !== "") {
      if (!/^\d+$/.test(decimals)) {
        return { ok: false, error: `amount "${value.trim()}" is not a number` };
      }
      fraction = Number(decimals) * (decimals.length === 1 ? 10 : 1);
    }
  }
  const total = whole * 100 + fraction;
  if (!Number.isSafeInteger(total)) {
    return { ok: false, error: `amount "${value.trim()}" is too large` };
  }
  return { ok: true, minor: negative ? -total : total };
}

export function isPositive(amount: number): boolean {
  return amount > 0;
}
