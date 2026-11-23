"""Unit tests for the RBC statement PDF to CSV script."""

import csv
import os
import shutil
import sqlite3
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import import_rbc_pdf as rbc  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent
VISA_PDF = ROOT / "samples" / "visa.pdf"
CHEQUING_PDF = ROOT / "samples" / "chequing.pdf"

# An automatic payment row has no reference number in the RBC layout.
VISA_AUTOMATIC_PAYMENT = """STATEMENT FROM OCT 16 TO NOV 16, 2026
TRANSACTION POSTING
DATE        DATE        ACTIVITY DESCRIPTION              AMOUNT ($)
NOV 05     NOV 05     AUTOMATIC PAYMENT -THANK YOU                -$517.21
NOV 06     NOV 09     EXAMPLE BOULDERING GYM VANCOUVER BC           $26.25
                      74100000000000000000001
"""

# The balance line follows the last row, which has no reference number.
VISA_ROW_WITHOUT_REFERENCE = """STATEMENT FROM OCT 16 TO NOV 16, 2026
DATE        DATE        ACTIVITY DESCRIPTION              AMOUNT ($)
NOV 16       NOV 16 CASH ADVANCE INTEREST 22.99%                             $0.19
                          TOTAL ACCOUNT BALANCE                                  $1,624.21

   Time to Pay
   This text is not part of any row.
"""


def sample_text(path: Path) -> str:
    """Read one sample PDF as layout text."""
    tool = shutil.which("pdftotext")
    if tool is None:
        raise unittest.SkipTest("pdftotext is not installed")
    return rbc.extract_text(path)


class HelperTests(unittest.TestCase):
    def test_amount_to_minor(self):
        self.assertEqual(rbc.amount_to_minor("$15.57"), 1557)
        self.assertEqual(rbc.amount_to_minor("-$1,426.76"), -142676)

    def test_format_minor(self):
        self.assertEqual(rbc.format_minor(-1557), "-15.57")
        self.assertEqual(rbc.format_minor(142676), "1426.76")

    def test_strip_place_removes_city_and_province(self):
        self.assertEqual(
            rbc.strip_place("EXAMPLE FOODS VANCOUVER BC"), "EXAMPLE FOODS"
        )
        self.assertEqual(
            rbc.strip_place("SQ *EXAMPLE UDON - BEATTVANCOUVER BC"),
            "SQ *EXAMPLE UDON",
        )

    def test_strip_place_removes_phone_and_region(self):
        self.assertEqual(
            rbc.strip_place("TCKTWEB*FORREALFRIDAYS 800-965-4827 QC"),
            "TCKTWEB*FORREALFRIDAYS",
        )

    def test_strip_place_keeps_description_without_region(self):
        self.assertEqual(
            rbc.strip_place("PAYMENT - THANK YOU / PAIEMENT - MERCI"),
            "PAYMENT - THANK YOU / PAIEMENT - MERCI",
        )

    def test_anchored_year_rolls_back(self):
        self.assertEqual(rbc.anchored_year(12, "2027-01-15"), 2026)
        self.assertEqual(rbc.anchored_year(9, "2026-10-15"), 2026)


class VisaTests(unittest.TestCase):
    def test_period_and_rows(self):
        statement = rbc.parse_visa(sample_text(VISA_PDF))
        self.assertEqual(statement.kind, "visa")
        self.assertEqual(statement.period_start, "2026-09-16")
        self.assertEqual(statement.period_end, "2026-10-15")
        self.assertEqual(len(statement.rows), 53)
        self.assertEqual(sum(r.amount_minor for r in statement.rows), 41753)

    def test_first_row_keeps_dates_reference_and_payee(self):
        statement = rbc.parse_visa(sample_text(VISA_PDF))
        row = statement.rows[0]
        self.assertEqual(row.transacted_on, "2026-09-14")
        self.assertEqual(row.posted_on, "2026-09-16")
        self.assertEqual(row.amount_minor, -1557)
        self.assertEqual(row.payee, "EXAMPLE STORE")
        self.assertEqual(row.reference, "74100000000000000000004")
        self.assertEqual(row.memo, "EXAMPLE STORE VANCOUVER BC")

    def test_payment_and_refund_are_money_in(self):
        statement = rbc.parse_visa(sample_text(VISA_PDF))
        amounts = [r.amount_minor for r in statement.rows]
        self.assertIn(142676, amounts)
        self.assertIn(2100, amounts)

    def test_wrapped_description_is_one_row(self):
        statement = rbc.parse_visa(sample_text(VISA_PDF))
        rows = [r for r in statement.rows if r.reference == "74100000000000000000005"]
        self.assertEqual(len(rows), 1)
        self.assertEqual(rows[0].payee, "SQ *EXAMPLE UDON")
        self.assertEqual(rows[0].amount_minor, -1835)

    def test_automatic_payment_has_no_reference(self):
        statement = rbc.parse_visa(VISA_AUTOMATIC_PAYMENT)
        self.assertEqual(len(statement.rows), 2)
        payment = statement.rows[0]
        self.assertEqual(payment.payee, "AUTOMATIC PAYMENT -THANK YOU")
        self.assertEqual(payment.amount_minor, 51721)
        self.assertEqual(payment.reference, "")
        self.assertEqual(statement.rows[1].reference, "74100000000000000000001")

    def test_summary_line_ends_a_row_with_no_reference(self):
        statement = rbc.parse_visa(VISA_ROW_WITHOUT_REFERENCE)
        self.assertEqual(len(statement.rows), 1)
        row = statement.rows[0]
        self.assertEqual(row.payee, "CASH ADVANCE INTEREST 22.99%")
        self.assertNotIn("TOTAL", row.memo)
        self.assertNotIn("Time to Pay", row.memo)


class ChequingTests(unittest.TestCase):
    def test_period_and_rows(self):
        statement = rbc.parse_chequing(sample_text(CHEQUING_PDF))
        self.assertEqual(statement.kind, "chequing")
        self.assertEqual(statement.period_start, "2026-09-18")
        self.assertEqual(statement.period_end, "2026-10-16")
        self.assertEqual(len(statement.rows), 12)
        self.assertEqual(sum(r.amount_minor for r in statement.rows), 500399)

    def test_withdrawal_and_deposit_signs(self):
        statement = rbc.parse_chequing(sample_text(CHEQUING_PDF))
        self.assertEqual(statement.rows[0].amount_minor, -3404)
        self.assertEqual(statement.rows[2].amount_minor, 7673)

    def test_continuation_rows_keep_the_date(self):
        statement = rbc.parse_chequing(sample_text(CHEQUING_PDF))
        loans = [r for r in statement.rows if r.payee == "EXAMPLE LOAN"]
        self.assertEqual(len(loans), 2)
        self.assertEqual([r.amount_minor for r in loans], [166900, 460400])
        self.assertEqual([r.posted_on for r in loans], ["2026-10-16", "2026-10-16"])

    def test_merchant_line_becomes_the_payee(self):
        statement = rbc.parse_chequing(sample_text(CHEQUING_PDF))
        row = statement.rows[1]
        self.assertEqual(row.payee, "EXAMPLE MERCHANT")
        self.assertIn("Contactless Interac purchase", row.memo)


class FilterTests(unittest.TestCase):
    def make_statement(self):
        rows = [
            rbc.CsvRow("2026-09-30", "2026-09-30", -100, "SEP", ""),
            rbc.CsvRow("2026-10-01", "2026-10-01", -200, "OCT 1", ""),
            rbc.CsvRow("2026-10-15", "2026-10-15", -300, "OCT 15", ""),
            rbc.CsvRow("2026-10-16", "2026-10-16", -400, "OCT 16", ""),
        ]
        return rbc.Statement("chequing", "2026-09-18", "2026-10-16", rows)

    def test_from_filters_by_posting_date(self):
        statement = rbc.filter_statement(self.make_statement(), "2026-10-01", None)
        self.assertEqual([r.payee for r in statement.rows], ["OCT 1", "OCT 15", "OCT 16"])
        self.assertEqual(statement.period_start, "2026-10-01")
        self.assertEqual(statement.period_end, "2026-10-16")

    def test_to_filters_and_clips_the_period(self):
        statement = rbc.filter_statement(self.make_statement(), None, "2026-10-15")
        self.assertEqual([r.payee for r in statement.rows], ["SEP", "OCT 1", "OCT 15"])
        self.assertEqual(statement.period_end, "2026-10-15")

    def test_from_and_to_work_together(self):
        statement = rbc.filter_statement(self.make_statement(), "2026-10-01", "2026-10-15")
        self.assertEqual([r.payee for r in statement.rows], ["OCT 1", "OCT 15"])
        self.assertEqual(statement.period_start, "2026-10-01")
        self.assertEqual(statement.period_end, "2026-10-15")

    def test_empty_range_is_refused(self):
        with self.assertRaises(ValueError):
            rbc.filter_statement(self.make_statement(), "2026-11-01", None)

    def test_bad_flag_date_is_refused(self):
        with self.assertRaises(ValueError):
            rbc.parse_arg_date("10/01/2026", "--from")


class CsvTests(unittest.TestCase):
    def test_csv_shape_and_amount_sign(self):
        statement = rbc.Statement(
            "visa", "2026-09-16", "2026-10-15",
            [
                rbc.CsvRow(
                    transacted_on="2026-09-14",
                    posted_on="2026-09-16",
                    amount_minor=-1557,
                    payee="EXAMPLE STORE",
                    memo="EXAMPLE STORE VANCOUVER BC",
                    reference="123",
                )
            ],
        )
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "statement.csv"
            rbc.write_csv(path, statement)
            self.assertEqual(path.stat().st_mode & 0o777, 0o600)
            with path.open(newline="", encoding="utf-8") as handle:
                rows = list(csv.reader(handle))
        self.assertEqual(rows[0], rbc.CSV_COLUMNS)
        self.assertEqual(
            rows[1],
            [
                "14 Sep 2026",
                "16 Sep 2026",
                "15.57",
                "EXAMPLE STORE",
                "EXAMPLE STORE VANCOUVER BC",
                "123",
            ],
        )


class AccountTests(unittest.TestCase):
    def test_check_account_requires_amex_format(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = os.path.join(tmp, "test.db")
            con = sqlite3.connect(path)
            con.execute(
                """CREATE TABLE accounts (
                       id INTEGER PRIMARY KEY, name TEXT, format TEXT)"""
            )
            con.execute(
                "INSERT INTO accounts (id, name, format) VALUES (1, 'RBC', '')"
            )
            con.commit()
            with self.assertRaises(ValueError):
                rbc.check_account(con, "RBC", None)
            con.execute("UPDATE accounts SET format = ? WHERE id = 1", (rbc.AMEX_FORMAT,))
            con.commit()
            self.assertEqual(rbc.check_account(con, "RBC", None), (1, "RBC"))
            con.close()

    def test_import_command_uses_account_name(self):
        statement = rbc.Statement("visa", "2026-09-16", "2026-10-15")
        command = rbc.import_command(Path("a.csv"), "RBC Visa", "Alex", statement)
        self.assertEqual(
            command,
            [
                "budget", "import", "--file", "a.csv", "--account", "RBC Visa",
                "--period-start", "2026-09-16", "--period-end", "2026-10-15",
                "--user", "Alex",
            ],
        )


if __name__ == "__main__":
    unittest.main()
