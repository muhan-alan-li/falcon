"""Unit tests for the Wealthsimple payee backfill script."""

import os
import sqlite3
import sys
import tempfile
import unittest
from datetime import date

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import backfill_wealthsimple_payees as bf  # noqa: E402


def csv_row(day, amount, payee="MERCHANT", line=2, memo=""):
    return bf.CsvRow(line, date.fromisoformat(day), amount, payee, memo, "nofx")


def txn(row_id, day, amount, payee="Prepaid Card", edited=""):
    return bf.Txn(row_id, date.fromisoformat(day), amount, payee, edited)


class AmountTests(unittest.TestCase):
    def test_minor_units(self):
        self.assertEqual(bf.amount_to_minor("-61.99"), -6199)
        self.assertEqual(bf.amount_to_minor("500.00"), 50000)

    def test_rejects_extra_decimals(self):
        with self.assertRaises(ValueError):
            bf.amount_to_minor("1.234")

    def test_payee_fallback(self):
        row = {"payee": "  ", "payee_email": " A B ", "transaction_sub_type": "X"}
        self.assertEqual(bf.row_payee(row), "A B")


class MatchTests(unittest.TestCase):
    def test_duplicate_amounts_match_by_nearest_date(self):
        rows = [csv_row("2026-10-05", -2625, line=2), csv_row("2026-10-20", -2625, line=3)]
        txns = [txn(1, "2026-10-06", -2625), txn(2, "2026-10-21", -2625)]
        changes, issues = bf.plan_changes(rows, txns, 2, False)
        self.assertEqual([c.txn_id for c in changes], [1, 2])
        self.assertEqual(issues, [])

    def test_user_edited_payee_is_skipped(self):
        rows = [csv_row("2026-10-05", -100)]
        txns = [txn(1, "2026-10-05", -100, edited="payee")]
        changes, issues = bf.plan_changes(rows, txns, 2, False)
        self.assertEqual(changes, [])
        self.assertIn("user-edited", issues[0])

    def test_ambiguous_match_is_skipped(self):
        rows = [csv_row("2026-10-05", -100)]
        txns = [txn(1, "2026-10-05", -100), txn(2, "2026-10-05", -100)]
        changes, issues = bf.plan_changes(rows, txns, 2, False)
        self.assertEqual(changes, [])
        self.assertIn("ambiguous", issues[0])

    def test_beyond_drift_is_unmatched(self):
        rows = [csv_row("2026-10-05", -100)]
        txns = [txn(1, "2026-10-20", -100)]
        changes, issues = bf.plan_changes(rows, txns, 2, False)
        self.assertEqual(changes, [])
        self.assertIn("no matching", issues[0])

    def test_edited_field_is_added(self):
        self.assertEqual(bf.add_edited_field("", "payee"), "payee")
        self.assertEqual(bf.add_edited_field("memo", "payee"), "memo,payee")
        self.assertEqual(bf.add_edited_field("payee", "payee"), "payee")


class ApplyTests(unittest.TestCase):
    def test_apply_writes_payee_and_edited_fields(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = os.path.join(tmp, "test.db")
            con = sqlite3.connect(path)
            con.execute(
                """CREATE TABLE transactions (
                       id INTEGER PRIMARY KEY, payee TEXT, memo TEXT,
                       user_edited_fields TEXT, updated_at TEXT, deleted_at TEXT)"""
            )
            con.execute(
                "INSERT INTO transactions VALUES (1, 'Prepaid Card', 'x', '', '', NULL)"
            )
            con.commit()
            changes = [
                bf.Change(1, "Prepaid Card", "REAL SHOP", None, "payee"),
            ]
            self.assertEqual(bf.apply_changes(con, changes), 1)
            row = con.execute(
                "SELECT payee, memo, user_edited_fields FROM transactions WHERE id = 1"
            ).fetchone()
            self.assertEqual(row, ("REAL SHOP", "x", "payee"))
            con.close()


if __name__ == "__main__":
    unittest.main()
