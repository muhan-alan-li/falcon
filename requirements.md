# Requirements

Status: accepted v0.2. Scope: version 0.1. The API contract is in `docs/api.md`.

## Purpose

Budget is a personal budgeting app for one user. It runs on a home server or a personal computer. It imports bank CSV files, stores transactions in SQLite, and lets the user review and label transactions.

Data stays on the machine. Version 0.1 has no cloud service, no multi-user access, and no authentication.

## Definitions

- **Account:** a bank or card account with one currency.
- **Statement:** one CSV file for one account and one period.
- **Transaction:** one money movement on one account.
- **Label:** a name that groups transactions. Labels are the base for budget categories.
- **Budget:** a monthly spending limit for one label.
- **Statement period:** the start and end date of one import.
- **Import:** one recorded CSV file and its metadata.

## Import

- **IMP-1** The user runs one command with a CSV file, an account, and a bank profile. The user can add an optional statement period.
- **IMP-2** The app records each file by its SHA-256 hash and refuses the same content twice. The hash covers the raw bytes and runs before the parse. The check runs before any write. The error names the file, the account, the first 12 hash characters, and the date of the first import.
- **IMP-3** The app adds every row. It does not compare rows with the database. The user removes duplicate rows by hand.
  - The user selects a past end date for each download. The bank then posts no new rows for that period.
  - Row dedupe starts with automatic download, in a later version.
  - A corrected row arrives as a new row. The user removes the old row.
- **IMP-4** An import is all or nothing. On a row error, the app stops and prints the file, line, and reason. The database keeps no partial statement.
- **IMP-5** The app copies the raw file into the data directory. It records the file name, stored path, hash, account, period, row count, and time.
- **IMP-6** The app lists all transactions, newest first. Each row shows its source import. The web list shows 100 rows per page. SQL supplies the total.
- **IMP-7** The parser reads quoted fields that contain newlines. The Amex file uses this format for city and province.
- **IMP-8** The importer stores amounts as signed minor units. Money out is negative. Money in is positive. The profile states the sign rule of the bank.

## Labels

- **LBL-1** A transaction has zero or one label. The user can apply a label and remove it.
- **LBL-2** The user can create, rename, and delete a label. Label deletion keeps the transactions.
- **LBL-3** The user can list transactions by label and transactions with no label.
- **LBL-4** Label names are unique and case-insensitive.

## Transactions

- **TXN-1** The user can create a transaction with an account, posted date, optional transacted date, amount, currency, payee, memo, and label. The transaction inherits the account currency.
- **TXN-2** The user can edit any field of a transaction.
- **TXN-3** The user can delete one transaction or a selection. Delete uses a tombstone: the app sets `deleted_at` and hides the row from normal views. A re-import returns the row as a new row.
- **TXN-4** The user can exclude a transaction. It stays visible and leaves the totals.

## Review

- **RPT-1** The user can filter by account, label, date range, free text, unlabeled rows, and excluded rows.
- **RPT-2** The list shows a total for the current filter. The total omits excluded rows.
- **RPT-3** The user can see net spend per label for one month. Net spend is the sum of `-amount_minor` for rows that are not deleted and not excluded. A refund offsets spend. Rows with no label form one group.

## Dashboard

- **DASH-1** The dashboard shows the latest completed statement period by default. A completed period ends before today. The user can select another completed period.
- **DASH-2** The dashboard shows money in, money out, net, daily average, transaction count, and charge count.
- **DASH-3** The dashboard shows expenses by label with the share of total expenses, the budget, and the remaining or over-budget amount.
- **DASH-4** The dashboard shows total period budget, spend in budgeted labels, spend in labels without a budget, and the count and amount over budget.
- **DASH-5** The dashboard shows the top merchants by charges and the latest transactions in the period.
- **DASH-6** Version 0.1 does not convert currencies. Dashboard totals assume one currency.

## Budgets

- **BUD-1** The user can set or clear one monthly budget for each label.
- **BUD-2** The period budget is the monthly budget times the number of calendar months in the statement period.
- **BUD-3** The budget comparison uses charges. A charge is a negative amount that is not deleted and not excluded.
- **BUD-4** The app compares budget spend per label. The app does not roll unused budget into the next period.

## Accounts

- **ACC-1** The user can create an account with a name, type (chequing, savings, credit card), and currency. Account creation is manual.
- **ACC-2** Every transaction belongs to one account and inherits its currency. Account deletion is not in scope.

## Data safety

- **DAT-1** The user can export all transactions to CSV. The default export omits deleted rows. A flag includes them.
- **DAT-2** The user can back up the database with one command while the app runs. The backup uses `VACUUM INTO`.

## Non-functional

- **NFR-1** Personal use only: one user and one server process. The server binds to localhost by default. The user can bind a LAN or Tailscale address. The app has no authentication. A browser mutation with an `Origin` header must have a same-origin host.
- **NFR-2** Go. SQLite in WAL mode.
- **NFR-3** A page of 100 transactions from a set of 10,000 renders in under one second. The measurement is the HTTP handler time.
- **NFR-4** No network calls, no telemetry, and no CDN. The app serves all scripts and styles from its own origin.
- **NFR-5** Amounts are integers in minor units. Never floats.
- **NFR-6** A broken bank format gives a clear error, not silent bad data.
- **NFR-7** The server uses one SQLite connection with a busy timeout of 5 seconds.

## Amex Canada profile

Profile name: `amex_ca`. Source: the online banking activity export.

| App field | Column | Rule |
| --- | --- | --- |
| `posted_on` | `Date Processed` | Parse `02 Jan 2006`. Store `YYYY-MM-DD`. |
| `transacted_on` | `Date` | Parse `02 Jan 2006`. |
| `payee` | `Merchant` | Remove repeated spaces. |
| `amount_minor` | `Amount` | Negate. Charges are positive in the file. |
| `currency` | account | CAD. The file has no currency column. |
| `external_id` | `Reference` | Remove the outer single quotes. |
| `memo` | `Additional Information` | |

The file has two decimal places and no thousands separator. Ignore `Foreign Spend Amount`, `Commission`, and `Exchange Rate` until a row has values.

The database has no unique index on `external_id` or on the transaction rows. The import record and the raw file stay until the user removes the data directory.

## Future

Automatic download adds row dedupe. The Amex `Reference` is the dedupe key, after a check that the reference survives a second download. A BMO profile needs its own sign rule.

Envelope budgets with rollover, charts, transfers, a mobile app, multi-user access, currency conversion, and public internet exposure are out of scope.
