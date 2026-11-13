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

export function currentMonth(): string {
  return currentDate().slice(0, 7);
}

function localDate(now: Date): string {
  const year = now.getFullYear();
  const month = String(now.getMonth() + 1).padStart(2, "0");
  const day = String(now.getDate()).padStart(2, "0");
  return `${year}-${month}-${day}`;
}

export function formatTimestamp(value: string): string {
  if (value.length >= 16 && value[10] === "T") {
    return value.slice(0, 16).replace("T", " ");
  }
  return value;
}
