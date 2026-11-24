const MONTH_NAMES = [
  "January",
  "February",
  "March",
  "April",
  "May",
  "June",
  "July",
  "August",
  "September",
  "October",
  "November",
  "December",
] as const;

export function formatMonthLabel(value: string): string {
  const match = /^(\d{4})-(\d{2})$/.exec(value);
  if (!match) {
    return value;
  }
  const year = match[1];
  const month = Number(match[2]);
  if (month < 1 || month > 12) {
    return value;
  }
  return `${MONTH_NAMES[month - 1]} ${year}`;
}

export function currentDate(): string {
  const now = new Date();
  return localDate(now);
}

export function daysAgo(days: number): string {
  const date = new Date();
  date.setDate(date.getDate() - days);
  return localDate(date);
}

export function currentMonth(): string {
  return currentDate().slice(0, 7);
}

export function previousMonth(value: string): string {
  const match = /^(\d{4})-(\d{2})$/.exec(value);
  if (!match) {
    return value;
  }
  const year = Number(match[1]);
  const month = Number(match[2]);
  if (month < 1 || month > 12) {
    return value;
  }
  const previous = month === 1 ? 12 : month - 1;
  const previousYear = month === 1 ? year - 1 : year;
  return `${previousYear}-${String(previous).padStart(2, "0")}`;
}

export function formatMonthShort(value: string): string {
  const match = /^(\d{4})-(\d{2})$/.exec(value);
  if (!match) {
    return value;
  }
  const month = Number(match[2]);
  if (month < 1 || month > 12) {
    return value;
  }
  const name = MONTH_NAMES[month - 1];
  return name === undefined ? value : name.slice(0, 3);
}

export function monthBounds(value: string): { from: string; to: string } {
  const match = /^(\d{4})-(\d{2})$/.exec(value);
  if (!match) {
    return { from: "", to: "" };
  }
  const month = Number(match[2]);
  if (month < 1 || month > 12) {
    return { from: "", to: "" };
  }
  const year = Number(match[1]);
  const lastDay = new Date(year, month, 0).getDate();
  return {
    from: `${value}-01`,
    to: `${value}-${String(lastDay).padStart(2, "0")}`,
  };
}

function localDate(now: Date): string {
  const year = now.getFullYear();
  const month = String(now.getMonth() + 1).padStart(2, "0");
  const day = String(now.getDate()).padStart(2, "0");
  return `${year}-${month}-${day}`;
}

const TIMESTAMP_PATTERN =
  /^(\d{4}-\d{2}-\d{2})[T ](\d{2}:\d{2}(?::\d{2}(?:\.\d+)?)?)(Z|[+-]\d{2}:?\d{2})?$/;

const timestampFormatters = new Map<string, Intl.DateTimeFormat>();

function timestampFormatter(timeZone?: string): Intl.DateTimeFormat {
  const key = timeZone ?? "";
  let formatter = timestampFormatters.get(key);
  if (!formatter) {
    formatter = new Intl.DateTimeFormat("en-CA", {
      timeZone,
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
      hourCycle: "h23",
    });
    timestampFormatters.set(key, formatter);
  }
  return formatter;
}

/**
 * Formats a stored timestamp in the given time zone, which defaults to the
 * browser zone. A calendar date stays as it is, because it has no time zone and
 * a conversion would move it to the previous day in a negative offset.
 */
export function formatTimestamp(value: string, timeZone?: string): string {
  const match = TIMESTAMP_PATTERN.exec(value);
  if (!match) {
    return value;
  }
  const [, day, clock, zone] = match;
  // The server stores UTC. A value with no designator is UTC, not browser time.
  const instant = new Date(`${day}T${clock}${zone ?? "Z"}`);
  if (Number.isNaN(instant.getTime())) {
    return value;
  }
  try {
    const parts = timestampFormatter(timeZone).formatToParts(instant);
    const fields: Record<string, string> = {};
    for (const part of parts) {
      fields[part.type] = part.value;
    }
    return `${fields.year}-${fields.month}-${fields.day} ${fields.hour}:${fields.minute}`;
  } catch {
    return value;
  }
}
