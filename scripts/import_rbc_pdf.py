#!/usr/bin/env python3
"""Convert RBC statement PDFs to CSV for `budget import`.

RBC has no public export API yet. This tool reads a statement PDF with the
poppler `pdftotext` tool. It writes a CSV in the shape of the amex_ca profile.
The target account must use format amex_ca. The Go importer stores the raw CSV,
checks the file hash, and writes the rows in one transaction.

Visa rows keep the transaction date, the posting date, and the reference number
when RBC prints one. An automatic payment row has no reference. Chequing rows
use the statement date for both dates. Money out is negative in the CSV amount,
so the amex profile negates it into the database.

The tool is a dry run by default. Pass --apply to write the CSV and import it.

Example:

    python3 scripts/import_rbc_pdf.py --account "Example Visa" --apply \
        "samples/visa.pdf"
"""

import argparse
import csv
import os
import re
import shutil
import sqlite3
import subprocess
import sys
from dataclasses import dataclass, field
from datetime import date
from pathlib import Path

CSV_COLUMNS = [
    "Date",
    "Date Processed",
    "Amount",
    "Merchant",
    "Additional Information",
    "Reference",
]
AMEX_FORMAT = "amex_ca"

MONTHS = {
    "JAN": 1,
    "FEB": 2,
    "MAR": 3,
    "APR": 4,
    "MAY": 5,
    "JUN": 6,
    "JUL": 7,
    "AUG": 8,
    "SEP": 9,
    "OCT": 10,
    "NOV": 11,
    "DEC": 12,
    "JANUARY": 1,
    "FEBRUARY": 2,
    "MARCH": 3,
    "APRIL": 4,
    "JUNE": 6,
    "JULY": 7,
    "AUGUST": 8,
    "SEPTEMBER": 9,
    "OCTOBER": 10,
    "NOVEMBER": 11,
    "DECEMBER": 12,
}

# Provinces, territories, and states that end an RBC merchant description.
REGIONS = {
    "AB", "BC", "MB", "NB", "NL", "NS", "NT", "NU", "ON", "PE", "QC", "SK", "YT",
    "AL", "AK", "AZ", "AR", "CA", "CO", "CT", "DE", "DC", "FL", "GA", "HI", "ID",
    "IL", "IN", "IA", "KS", "KY", "LA", "ME", "MD", "MA", "MI", "MN", "MS", "MO",
    "MT", "NE", "NV", "NH", "NJ", "NM", "NY", "NC", "ND", "OH", "OK", "OR", "PA",
    "RI", "SC", "SD", "TN", "TX", "UT", "VT", "VA", "WA", "WV", "WI", "WY",
}

VISA_PERIOD_RE = re.compile(
    r"STATEMENT FROM\s+([A-Z]{3})\s+(\d{1,2})\s+TO\s+"
    r"([A-Z]{3})\s+(\d{1,2}),\s*(\d{4})",
    re.IGNORECASE,
)
VISA_TXN_RE = re.compile(
    r"^\s*([A-Z]{3})\s+(\d{1,2})\s+([A-Z]{3})\s+(\d{1,2})\s+(.*?)\s*$"
)
VISA_AMOUNT_RE = re.compile(r"(-?\$[\d,]+\.\d{2})")
VISA_AMOUNT_HEADER = "AMOUNT ($)"
REFERENCE_RE = re.compile(r"^\s*(\d{15,})(?:\s|$)")

CHEQUING_PERIOD_RE = re.compile(
    r"From\s+([A-Z][a-z]+)\s+(\d{1,2}),\s*(\d{4})\s+to\s+"
    r"([A-Z][a-z]+)\s+(\d{1,2}),\s*(\d{4})",
    re.IGNORECASE,
)
CHEQUING_DATE_RE = re.compile(r"^\s*(\d{1,2})\s+([A-Z][a-z]{2})\s+")
CHEQUING_MONEY_RE = re.compile(r"^\s*([\d,]+\.\d{2})\s*$")
WITHDRAWALS_HEADER = "Withdrawals ($)"
DEPOSITS_HEADER = "Deposits ($)"
BALANCE_HEADER = "Balance ($)"


@dataclass
class CsvRow:
    """One row of the amex_ca CSV shape. AmountMinor uses the ledger sign."""

    transacted_on: str
    posted_on: str
    amount_minor: int
    payee: str
    memo: str
    reference: str = ""


@dataclass
class Statement:
    """One parsed statement file."""

    kind: str
    period_start: str
    period_end: str
    rows: list[CsvRow] = field(default_factory=list)


def normalize(value: str) -> str:
    """Collapse whitespace in one text field."""
    return " ".join(value.split())


def is_city(token: str) -> bool:
    """Report whether a token can be a city name."""
    return len(token) >= 3 and token.replace(".", "").isalpha()


def strip_place(description: str) -> str:
    """Remove a trailing city and region from one merchant description."""
    tokens = normalize(description).split(" ")
    if not tokens:
        return ""
    if tokens[-1].upper() in REGIONS:
        tokens.pop()
        if tokens and re.fullmatch(r"\d{3}-\d{3}-\d{4}|\d+", tokens[-1]):
            tokens.pop()
        elif tokens and is_city(tokens[-1]):
            tokens.pop()
    return " ".join(tokens).rstrip(" -,")


def amount_to_minor(value: str) -> int:
    """Convert a statement amount to exact minor units."""
    text = value.replace("$", "").replace(",", "").strip()
    negative = text.startswith("-")
    whole, fraction = text.lstrip("+-").split(".")
    minor = int(whole) * 100 + int(fraction)
    return -minor if negative else minor


def format_minor(amount_minor: int) -> str:
    """Write minor units as a decimal string with two places."""
    sign = "-" if amount_minor < 0 else ""
    value = abs(amount_minor)
    return f"{sign}{value // 100}.{value % 100:02d}"


def display_date(iso_date: str) -> str:
    """Change an ISO date to the amex_ca layout."""
    return date.fromisoformat(iso_date).strftime("%d %b %Y")


def anchored_year(month: int, period_end: str) -> int:
    """Return the year of a date inside the statement period."""
    end = date.fromisoformat(period_end)
    return end.year - 1 if month > end.month else end.year


def iso_date(month_name: str, day: int, year: int) -> str:
    """Build one ISO date from a month name and a day."""
    month = MONTHS[month_name.upper()]
    return date(year, month, day).isoformat()


def extract_text(pdf_path: Path) -> str:
    """Read one PDF as layout text with poppler."""
    tool = shutil.which("pdftotext")
    if tool is None:
        raise ValueError("pdftotext is not installed; install poppler-utils")
    result = subprocess.run(
        [tool, "-layout", str(pdf_path), "-"],
        capture_output=True,
        text=True,
        check=False,
    )
    if result.returncode != 0:
        raise ValueError(f"pdftotext failed: {result.stderr.strip()}")
    return result.stdout


def detect_kind(text: str) -> str:
    """Return the statement type from the text markers."""
    upper = text.upper()
    if "STATEMENT FROM" in upper and "VISA" in upper:
        return "visa"
    if "YOUR RBC PERSONAL BANKING ACCOUNT STATEMENT" in upper:
        return "chequing"
    raise ValueError("unknown RBC statement type; expected a Visa or chequing statement")


def parse_period(text: str, kind: str) -> tuple[str, str]:
    """Read the period start and end from the statement header."""
    if kind == "visa":
        match = VISA_PERIOD_RE.search(text)
        if match is None:
            raise ValueError("no Visa statement period in the header")
        start_month, start_day, end_month, end_day, year = match.groups()
        start_year = int(year)
        if MONTHS[start_month.upper()] > MONTHS[end_month.upper()]:
            start_year -= 1
        return (
            iso_date(start_month, int(start_day), start_year),
            iso_date(end_month, int(end_day), int(year)),
        )

    match = CHEQUING_PERIOD_RE.search(text)
    if match is None:
        raise ValueError("no chequing statement period in the header")
    start_month, start_day, start_year, end_month, end_day, end_year = match.groups()
    return (
        iso_date(start_month, int(start_day), int(start_year)),
        iso_date(end_month, int(end_day), int(end_year)),
    )


def parse_visa(text: str) -> Statement:
    """Parse one Visa statement from layout text."""
    period_start, period_end = parse_period(text, "visa")
    statement = Statement("visa", period_start, period_end)
    current: CsvRow | None = None
    current_parts: list[str] = []
    amount_col: int | None = None

    for line in text.splitlines():
        if VISA_AMOUNT_HEADER in line:
            amount_col = line.find(VISA_AMOUNT_HEADER)
            continue
        match = VISA_TXN_RE.match(line)
        if match is not None:
            # A row ends at its reference line. The next transaction also ends
            # it: RBC prints no reference for an automatic payment.
            current = None
            current_parts = []
            if amount_col is None:
                raise ValueError("Visa transaction has no amount column")
            transacted_month, transacted_day, posted_month, posted_day, _ = match.groups()
            search_start = max(0, amount_col - 12)
            amount_match = VISA_AMOUNT_RE.search(line[search_start : amount_col + 24])
            if amount_match is None:
                raise ValueError(f"Visa transaction has no amount: {normalize(line)}")
            amount_start = search_start + amount_match.start()
            description = normalize(line[match.start(5) : amount_start])
            if not description:
                raise ValueError("Visa transaction has no description")
            transacted = iso_date(
                transacted_month, int(transacted_day), anchored_year(MONTHS[transacted_month], period_end)
            )
            posted = iso_date(
                posted_month, int(posted_day), anchored_year(MONTHS[posted_month], period_end)
            )
            raw = amount_to_minor(amount_match.group(1))
            current = CsvRow(
                transacted_on=transacted,
                posted_on=posted,
                amount_minor=-raw,
                payee=description,
                memo=description,
            )
            current_parts = [description]
            statement.rows.append(current)
            continue

        reference = REFERENCE_RE.match(line)
        if reference is not None and current is not None:
            current.reference = reference.group(1)
            current = None
            current_parts = []
            continue

        if current is not None and VISA_AMOUNT_RE.search(line):
            # A summary line with money ends the last row. RBC prints no
            # reference for an interest or payment row.
            current = None
            current_parts = []
            continue

        if current is not None and line.strip():
            current_parts.append(normalize(line))
            full = normalize(" ".join(current_parts))
            current.memo = full
            current.payee = strip_place(full)

    # The last row can have no reference line. It is already in the rows.
    for row in statement.rows:
        row.payee = strip_place(row.memo)[:200]
    return statement


def column_bounds(header: str) -> tuple[int, int, int]:
    """Find the x positions of the three money columns in one header."""
    withdrawals = header.find(WITHDRAWALS_HEADER)
    deposits = header.find(DEPOSITS_HEADER)
    balance = header.find(BALANCE_HEADER)
    if min(withdrawals, deposits, balance) < 0:
        raise ValueError("chequing header is missing a money column")
    return withdrawals, deposits, balance


def slice_amount(line: str, start: int, end: int) -> int | None:
    """Read one money column. A blank column returns None."""
    text = line[start:end].strip()
    if not text:
        return None
    match = CHEQUING_MONEY_RE.match(text)
    if match is None:
        raise ValueError(f"bad amount in chequing column: {text!r}")
    return amount_to_minor(match.group(1))


def parse_chequing(text: str) -> Statement:
    """Parse one chequing statement from layout text."""
    period_start, period_end = parse_period(text, "chequing")
    statement = Statement("chequing", period_start, period_end)
    bounds: tuple[int, int, int] | None = None
    in_details = False
    current_day = ""
    pending: list[str] = []

    for line in text.splitlines():
        if "Your RBC personal banking account statement" in line:
            in_details = False
            bounds = None
            continue
        if "Details of your account activity" in line:
            in_details = True
            bounds = None
            continue
        if not in_details:
            continue
        if WITHDRAWALS_HEADER in line and DEPOSITS_HEADER in line:
            bounds = column_bounds(line)
            continue
        if bounds is None:
            continue
        if "Important information about your account" in line:
            break
        if "Opening Balance" in line or "Closing Balance" in line:
            continue
        if not line.strip():
            continue

        withdrawals, deposits, _ = bounds
        match = CHEQUING_DATE_RE.match(line)
        description_end = 0
        if match is not None:
            day, month = match.groups()
            current_day = iso_date(month, int(day), anchored_year(MONTHS[month.upper()], period_end))
            description_end = match.end()

        description = normalize(line[description_end:withdrawals])
        if description.startswith("RBPDA") or description.startswith("Date "):
            continue
        if description == "Date" or CHEQUING_DATE_RE.match(description):
            continue
        withdrawal = slice_amount(line, withdrawals, deposits)
        deposit = slice_amount(line, deposits, bounds[2])
        if withdrawal is None and deposit is None:
            if description:
                pending.append(description)
            continue

        parts = pending + [description]
        pending = []
        if not current_day:
            raise ValueError("chequing amount has no date")
        if withdrawal is not None:
            amount_minor = -withdrawal
        else:
            amount_minor = deposit or 0
        memo = " | ".join(parts)[:500]
        statement.rows.append(
            CsvRow(
                transacted_on=current_day,
                posted_on=current_day,
                amount_minor=amount_minor,
                payee=strip_place(parts[-1]),
                memo=memo,
            )
        )
    return statement


def parse_statement(text: str) -> Statement:
    """Parse one statement from layout text."""
    kind = detect_kind(text)
    if kind == "visa":
        return parse_visa(text)
    return parse_chequing(text)


def parse_arg_date(value: str | None, flag: str) -> str | None:
    """Validate one ISO date from a command line flag."""
    if value is None:
        return None
    try:
        return date.fromisoformat(value.strip()).isoformat()
    except ValueError as exc:
        raise ValueError(f"{flag} must use YYYY-MM-DD") from exc


def filter_statement(statement: Statement, date_from: str | None, date_to: str | None) -> Statement:
    """Keep rows in a posting-date range. Refuse a statement with no rows."""
    if date_from is None and date_to is None:
        return statement
    statement.rows = [
        row
        for row in statement.rows
        if (date_from is None or row.posted_on >= date_from)
        and (date_to is None or row.posted_on <= date_to)
    ]
    if not statement.rows:
        raise ValueError(f"no rows in the posting-date range for {statement.kind}")
    if date_from is not None:
        statement.period_start = max(statement.period_start, date_from)
    if date_to is not None:
        statement.period_end = min(statement.period_end, date_to)
    if statement.period_start > statement.period_end:
        raise ValueError("the posting-date range is outside the statement period")
    return statement


def csv_amount(row: CsvRow) -> str:
    """Write the CSV amount. The amex profile negates this value."""
    return format_minor(-row.amount_minor)


def write_csv(path: Path, statement: Statement) -> None:
    """Write one statement as an amex_ca CSV file with mode 0600."""
    descriptor = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    with os.fdopen(descriptor, "w", newline="", encoding="utf-8") as handle:
        writer = csv.writer(handle, lineterminator="\n")
        writer.writerow(CSV_COLUMNS)
        for row in statement.rows:
            writer.writerow(
                [
                    display_date(row.transacted_on),
                    display_date(row.posted_on),
                    csv_amount(row),
                    row.payee,
                    row.memo[:500],
                    row.reference,
                ]
            )
    os.chmod(path, 0o600)


def open_db(data_dir: str, db_path: str | None) -> sqlite3.Connection:
    """Open the SQLite database in read-only mode."""
    path = db_path or os.path.join(data_dir, "budget.db")
    if not os.path.exists(path):
        raise ValueError(f"database not found: {path}")
    uri = f"file:{Path(path).resolve()}?mode=ro"
    con = sqlite3.connect(uri, uri=True, timeout=5)
    con.execute("PRAGMA busy_timeout = 5000")
    return con


def check_account(con: sqlite3.Connection, name: str, account_id: int | None) -> tuple[int, str]:
    """Resolve the target account and check that it uses the amex_ca format."""
    if account_id is not None:
        row = con.execute(
            "SELECT name, format FROM accounts WHERE id = ?", (account_id,)
        ).fetchone()
        if row is None:
            raise ValueError(f"account id {account_id} does not exist")
        account_name, account_format = row
    else:
        rows = con.execute(
            "SELECT id, name, format FROM accounts WHERE name = ? COLLATE NOCASE", (name,)
        ).fetchall()
        if len(rows) != 1:
            raise ValueError(
                f"expected one account named {name!r}, found {len(rows)}; pass --account-id"
            )
        account_id, account_name, account_format = rows[0]
    if account_format != AMEX_FORMAT:
        raise ValueError(
            f"account {account_name!r} has format {account_format!r}; "
            f"set the format to {AMEX_FORMAT!r} before you import"
        )
    return account_id, account_name


def import_command(csv_path: Path, account: str, user: str, period: Statement) -> list[str]:
    """Build the budget import command for one CSV file."""
    command = [
        "budget",
        "import",
        "--file",
        str(csv_path),
        "--account",
        account,
        "--period-start",
        period.period_start,
        "--period-end",
        period.period_end,
    ]
    if user:
        command += ["--user", user]
    return command


def print_summary(pdf_path: Path, statement: Statement) -> None:
    """Print the result of one parsed statement."""
    total = sum(row.amount_minor for row in statement.rows)
    print(f"{pdf_path.name}: {statement.kind}, {len(statement.rows)} rows")
    print(f"  period: {statement.period_start} to {statement.period_end}")
    print(f"  net: {format_minor(total)}")
    for row in statement.rows[:3]:
        print(f"  {row.posted_on} {format_minor(row.amount_minor):>10}  {row.payee}")


def build_parser() -> argparse.ArgumentParser:
    """Build the command line parser."""
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("pdf", nargs="+", help="one or more RBC statement PDF files")
    parser.add_argument("--account", help="account name; pass --account-id if names repeat")
    parser.add_argument("--account-id", type=int, help="account id; use if names repeat")
    parser.add_argument("--user", help="user name; empty searches every user")
    parser.add_argument(
        "--from",
        dest="date_from",
        help="earliest posting date to import, as YYYY-MM-DD",
    )
    parser.add_argument(
        "--to",
        dest="date_to",
        help="latest posting date to import, as YYYY-MM-DD",
    )
    parser.add_argument(
        "--data-dir",
        default=os.environ.get("BUDGET_DATA_DIR", "./data"),
        help="directory that holds budget.db",
    )
    parser.add_argument("--db", help="full path to the SQLite database")
    parser.add_argument(
        "--apply", action="store_true", help="write the CSV files and run budget import"
    )
    return parser


def main(argv: list[str] | None = None) -> int:
    """Parse each PDF and import it when --apply is set."""
    args = build_parser().parse_args(argv)
    if args.account is None and args.account_id is None:
        print("error: pass --account or --account-id", file=sys.stderr)
        return 2

    try:
        con = open_db(args.data_dir, args.db)
        try:
            account_id, account_name = check_account(con, args.account or "", args.account_id)
        finally:
            con.close()
    except (OSError, ValueError, sqlite3.Error) as exc:
        print(f"error: {exc}", file=sys.stderr)
        return 1

    statements: list[tuple[Path, Statement]] = []
    try:
        date_from = parse_arg_date(args.date_from, "--from")
        date_to = parse_arg_date(args.date_to, "--to")
        if date_from is not None and date_to is not None and date_from > date_to:
            raise ValueError("--from is after --to")
        for raw_path in args.pdf:
            pdf_path = Path(raw_path)
            text = extract_text(pdf_path)
            statement = filter_statement(parse_statement(text), date_from, date_to)
            statements.append((pdf_path, statement))
    except (OSError, ValueError) as exc:
        print(f"error: {exc}", file=sys.stderr)
        return 1

    if not args.apply:
        for pdf_path, statement in statements:
            print_summary(pdf_path, statement)
            csv_path = pdf_path.with_suffix(".csv")
            command = import_command(csv_path, account_name, args.user or "", statement)
            print("  import command (the CSV appears with --apply):")
            print("    " + " ".join(command))
        print()
        print("No files written. Pass --apply to import the statements.")
        return 0

    for pdf_path, statement in statements:
        csv_path = pdf_path.with_suffix(".csv")
        try:
            write_csv(csv_path, statement)
            command = import_command(csv_path, account_name, args.user or "", statement)
            print(f"import {pdf_path.name}: {csv_path}")
            subprocess.run(command, check=True)
        except (OSError, ValueError, subprocess.CalledProcessError) as exc:
            print(f"error: {exc}", file=sys.stderr)
            return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
