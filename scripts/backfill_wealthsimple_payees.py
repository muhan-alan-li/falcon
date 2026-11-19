#!/usr/bin/env python3
"""Copy Wealthsimple CSV merchant names into Plaid transactions.

Plaid gives Wealthsimple Cash purchases a generic payee. The CSV export keeps
the real merchant name. This tool matches each CSV row to a Plaid row by
amount and date. It then writes the merchant name to the payee field.

The tool is a dry run by default. Pass --apply to write to the database.

Example:

    python3 scripts/backfill_wealthsimple_payees.py \\
        --csv samples/chequing-activities-2026-11-18.csv --apply
"""

import argparse
import csv
import os
import sqlite3
import sys
from dataclasses import dataclass
from datetime import date, datetime, timedelta, timezone
from decimal import Decimal, InvalidOperation

DEFAULT_CSV = "samples/chequing-activities-2026-11-18.csv"
CURRENCY = "CAD"


@dataclass(frozen=True)
class CsvRow:
    line: int
    posted_on: date
    amount_minor: int
    payee: str
    memo: str
    account_name: str


@dataclass(frozen=True)
class Txn:
    id: int
    posted_on: date
    amount_minor: int
    payee: str
    edited_fields: str


@dataclass(frozen=True)
class Change:
    txn_id: int
    old_payee: str
    new_payee: str
    new_memo: str | None
    edited_fields: str


def amount_to_minor(text: str) -> int:
    """Convert a decimal amount to exact minor units."""
    try:
        value = Decimal(text.strip()) * 100
    except InvalidOperation as exc:
        raise ValueError(f"bad amount {text!r}") from exc
    if value != value.to_integral_value():
        raise ValueError(f"amount {text!r} has more than two decimals")
    return int(value)


def normalize(value: str) -> str:
    """Collapse whitespace in a text field."""
    return " ".join(value.split())


def row_payee(row: dict[str, str]) -> str:
    """Return the best payee from one CSV row."""
    for name in ("payee", "payee_email", "transaction_sub_type", "transaction_type"):
        payee = normalize(row.get(name, ""))
        if payee:
            return payee
    return ""


def parse_csv(path: str) -> list[CsvRow]:
    """Read and validate the Wealthsimple activity export."""
    required = {
        "transaction_date",
        "payee",
        "payee_email",
        "transaction_sub_type",
        "transaction_type",
        "amount",
        "currency",
        "notes",
        "account_name",
    }
    with open(path, newline="", encoding="utf-8-sig") as handle:
        reader = csv.DictReader(handle)
        missing = required.difference(reader.fieldnames or [])
        if missing:
            raise ValueError(f"missing CSV columns: {', '.join(sorted(missing))}")
        rows = []
        for line, raw in enumerate(reader, start=2):
            try:
                posted_on = date.fromisoformat(raw["transaction_date"].strip())
            except ValueError as exc:
                raise ValueError(f"line {line}: bad transaction_date") from exc
            try:
                amount = amount_to_minor(raw["amount"])
            except ValueError as exc:
                raise ValueError(f"line {line}: {exc}") from exc
            currency = normalize(raw["currency"]).upper()
            if currency != CURRENCY:
                raise ValueError(f"line {line}: currency is {currency}, not {CURRENCY}")
            rows.append(
                CsvRow(
                    line=line,
                    posted_on=posted_on,
                    amount_minor=amount,
                    payee=row_payee(raw),
                    memo=normalize(raw["notes"]),
                    account_name=normalize(raw["account_name"]),
                )
            )
    if not rows:
        raise ValueError("the CSV file has no rows")
    return rows


def open_db(data_dir: str, db_path: str | None) -> sqlite3.Connection:
    """Open the SQLite database with a busy timeout."""
    path = db_path or os.path.join(data_dir, "budget.db")
    if not os.path.exists(path):
        raise ValueError(f"database not found: {path}")
    con = sqlite3.connect(path, timeout=5)
    con.execute("PRAGMA busy_timeout = 5000")
    return con


def find_account(con: sqlite3.Connection, name: str, account_id: int | None) -> tuple[int, str]:
    """Resolve the target account by id or by name."""
    if account_id is not None:
        row = con.execute("SELECT name FROM accounts WHERE id = ?", (account_id,)).fetchone()
        if row is None:
            raise ValueError(f"account id {account_id} does not exist")
        return account_id, row[0]
    rows = con.execute(
        "SELECT id, name FROM accounts WHERE name = ? COLLATE NOCASE", (name,)
    ).fetchall()
    if len(rows) != 1:
        raise ValueError(
            f"expected one account named {name!r}, found {len(rows)}; pass --account-id"
        )
    return rows[0][0], rows[0][1]


def load_txns(con: sqlite3.Connection, account_id: int) -> list[Txn]:
    """Read the Plaid rows that can receive a new payee."""
    rows = con.execute(
        """SELECT id, posted_on, amount_minor, payee, user_edited_fields
           FROM transactions
           WHERE account_id = ? AND source = 'plaid' AND deleted_at IS NULL""",
        (account_id,),
    ).fetchall()
    out = []
    for txn_id, posted_on, amount, payee, edited in rows:
        out.append(
            Txn(
                id=txn_id,
                posted_on=date.fromisoformat(posted_on),
                amount_minor=amount,
                payee=payee,
                edited_fields=edited or "",
            )
        )
    return out


def add_edited_field(fields: str, name: str) -> str:
    """Add a field name to the edited-fields list."""
    parts = fields.split(",") if fields else []
    if name in parts:
        return fields
    parts.append(name)
    return ",".join(parts)


def plan_changes(
    csv_rows: list[CsvRow], txns: list[Txn], max_drift: int, include_memo: bool
) -> tuple[list[Change], list[str]]:
    """Match each CSV row to one transaction and build the change list."""
    by_amount: dict[int, list[Txn]] = {}
    for txn in txns:
        by_amount.setdefault(txn.amount_minor, []).append(txn)

    used: set[int] = set()
    changes: list[Change] = []
    issues: list[str] = []
    for row in sorted(csv_rows, key=lambda r: (r.posted_on, r.line)):
        candidates = [
            t
            for t in by_amount.get(row.amount_minor, [])
            if t.id not in used
            and abs((t.posted_on - row.posted_on).days) <= max_drift
        ]
        if not candidates:
            issues.append(f"line {row.line}: no matching transaction for {row.payee}")
            continue
        drift = min(abs((t.posted_on - row.posted_on).days) for t in candidates)
        best = [t for t in candidates if abs((t.posted_on - row.posted_on).days) == drift]
        if len(best) > 1:
            ids = ", ".join(str(t.id) for t in best)
            issues.append(f"line {row.line}: ambiguous match for {row.payee} (ids {ids})")
            continue

        txn = best[0]
        used.add(txn.id)
        if "payee" in txn.edited_fields.split(","):
            if txn.payee == row.payee:
                issues.append(f"line {row.line}: transaction {txn.id} already has this payee")
            else:
                issues.append(f"line {row.line}: transaction {txn.id} has a user-edited payee")
            continue
        new_memo = row.memo if include_memo and row.memo else None
        if txn.payee == row.payee and (new_memo is None):
            continue
        fields = add_edited_field(txn.edited_fields, "payee")
        if new_memo is not None and "memo" not in fields.split(","):
            fields = add_edited_field(fields, "memo")
        changes.append(
            Change(
                txn_id=txn.id,
                old_payee=txn.payee,
                new_payee=row.payee,
                new_memo=new_memo,
                edited_fields=fields,
            )
        )
    return changes, issues


def apply_changes(con: sqlite3.Connection, changes: list[Change]) -> int:
    """Write the planned changes in one transaction."""
    if not changes:
        return 0
    now = datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    with con:
        for change in changes:
            if change.new_memo is None:
                con.execute(
                    """UPDATE transactions
                       SET payee = ?, user_edited_fields = ?, updated_at = ?
                       WHERE id = ? AND deleted_at IS NULL""",
                    (change.new_payee, change.edited_fields, now, change.txn_id),
                )
            else:
                con.execute(
                    """UPDATE transactions
                       SET payee = ?, memo = ?, user_edited_fields = ?, updated_at = ?
                       WHERE id = ? AND deleted_at IS NULL""",
                    (
                        change.new_payee,
                        change.new_memo,
                        change.edited_fields,
                        now,
                        change.txn_id,
                    ),
                )
    return len(changes)


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--csv", default=DEFAULT_CSV, help="Wealthsimple activity CSV")
    parser.add_argument(
        "--data-dir",
        default=os.environ.get("BUDGET_DATA_DIR", "./data"),
        help="directory that holds budget.db",
    )
    parser.add_argument("--db", help="full path to the SQLite database")
    parser.add_argument("--account", help="account name; default is the CSV account_name")
    parser.add_argument("--account-id", type=int, help="account id; use if names repeat")
    parser.add_argument(
        "--max-drift",
        type=int,
        default=2,
        help="maximum day difference between the CSV date and the posted date",
    )
    parser.add_argument(
        "--include-memo",
        action="store_true",
        help="also copy non-empty CSV notes into the memo field",
    )
    parser.add_argument(
        "--apply", action="store_true", help="write changes; default is a dry run"
    )
    return parser


def main(argv: list[str] | None = None) -> int:
    args = build_parser().parse_args(argv)
    try:
        rows = parse_csv(args.csv)
        con = open_db(args.data_dir, args.db)
        try:
            name = args.account or rows[0].account_name
            if not name and args.account_id is None:
                raise ValueError("the CSV has no account_name; pass --account")
            account_id, account_name = find_account(con, name, args.account_id)
            txns = load_txns(con, account_id)
            changes, issues = plan_changes(rows, txns, args.max_drift, args.include_memo)
        finally:
            con.close()
    except (OSError, ValueError, sqlite3.Error) as exc:
        print(f"error: {exc}", file=sys.stderr)
        return 1

    mode = "APPLY" if args.apply else "DRY RUN"
    print(f"CSV: {args.csv} ({len(rows)} rows)")
    print(f"Account: {account_name} (id {account_id})")
    print(f"Mode: {mode}")
    print()
    if changes:
        print(f"Planned changes ({len(changes)}):")
        for change in changes:
            print(f"  id {change.txn_id}: {change.old_payee!r} -> {change.new_payee!r}")
    else:
        print("Planned changes (0): none")
    if issues:
        print()
        print(f"Skipped or unmatched ({len(issues)}):")
        for issue in issues:
            print(f"  {issue}")

    if not args.apply:
        print()
        print("No changes written. Pass --apply to update the database.")
        return 0

    con = open_db(args.data_dir, args.db)
    try:
        count = apply_changes(con, changes)
    finally:
        con.close()
    print()
    print(f"Updated {count} transaction(s).")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
