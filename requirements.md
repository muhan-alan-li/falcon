# Requirements

Status: accepted v0.2. Scope: first usable version. Implemented in version 0.1.

Version 0.2 records the decisions from `docs/review.md`. The API contract is in `docs/api.md`.

## Purpose

A personal budgeting app for one user. The user runs the app on a home server or on a personal computer. The app ingests bank CSV exports, stores transactions in SQLite, and lets the user review and label transactions. Budget envelopes come later.

Data stays on the machine. No cloud services. The app does not provide multi-user access or authentication in version 0.1.

## Definitions

- **Account**: a bank or card account. Each account has a currency.
- **Statement**: one CSV file for one account and one period.
- **Transaction**: one money movement on one account.
- **Label**: a name applied to transactions to group them. Labels are the base for budget categories later.

## Functional requirements

### Import

- **IMP-1** The user runs one import command. The user provides the CSV file path, the account, and the bank profile. The user can provide an optional statement period.
- **IMP-2** The app records each ingested file by SHA-256 hash. It refuses to ingest the same file twice.
  - The hash covers the raw bytes of the file. The app hashes the file before it parses the rows.
  - "The same file" means the same content. The file name does not matter, because a bank can use one name for every download.
  - The check runs before the app writes anything. The command stops with an error. The error names the file, the account, the first 12 characters of the hash, and the date of the first import.
- **IMP-3** The app adds every row of the file. The app does not compare the rows with the rows in the database. The user removes duplicate rows by hand.
  - The user picks an end date in the past for each download. Then the bank posts no new rows for that period, and the app creates no duplicate.
  - The app adds row dedupe logic in the version that downloads statements automatically. That version needs no manual cleanup.
  - A row that the bank corrects arrives as a new row. The user removes the old row by hand.
- **IMP-4** An import is all or nothing. On a row error, the import aborts and prints the file, line, and reason. The database keeps no partial statement.
- **IMP-5** The app copies the raw file into a managed data directory. The app keeps an import log: file name, stored path, hash, account, period, row count, and timestamp.
- **IMP-6** The app lists all transactions. Default sort is date, newest first. Each row shows its source import, so the user can find the rows of one file. The web list shows 100 rows per page. The list total comes from SQL, not from the page rows.
- **IMP-7** The parser handles quoted fields that contain newlines. Amex wraps the city and province across two lines.
- **IMP-8** Imports normalize every amount to signed minor units. Money out is negative. Money in is positive. Each profile states whether the bank signs amounts this way or the reverse.

### Labels

- **LBL-1** A transaction has zero or one label. I can apply a label and remove it.
- **LBL-2** I can create, rename, and delete a label. Deleting a label does not delete transactions.
- **LBL-3** I can list transactions by label, and list transactions with no label.
- **LBL-4** Label names are unique, case-insensitive.

### Manual transactions

- **TXN-1** I can create a transaction by hand: account, date, amount, currency, payee, memo, label.
- **TXN-2** I can edit any field of a transaction.
- **TXN-3** I can delete a transaction. I can delete a selection of transactions in one action. The app uses a tombstone delete: it sets `deleted_at` and hides the row from normal views. A re-import can bring the row back as a new row. The user removes it again.
- **TXN-4** I can mark a transaction as excluded. It stays visible but out of totals.

### Review

- **RPT-1** I can filter by account, label, date range, and free text.
- **RPT-2** The list shows a total for the current filter.
- **RPT-3** I can see spend per label for a month.

### Accounts

- **ACC-1** I can create an account with a name, type (chequing, savings, credit card), and currency.
- **ACC-2** Every transaction belongs to one account and inherits its currency.

### Data safety

- **DAT-1** I can export all transactions to CSV. The default export omits deleted rows. A flag includes them.
- **DAT-2** I can back up the database with one command while the app runs. The backup uses `VACUUM INTO`.

## Non-functional

- **NFR-1** Personal use only. One user. One server process. The server binds to localhost by default. The user can bind the server to a local network address. The app does not require authentication in version 0.1. A browser mutation with an `Origin` header must have a same-origin host.
- **NFR-2** Go. SQLite in WAL mode.
- **NFR-3** A page of 100 transactions from a set of 10,000 transactions renders in under one second. The database holds the test set. The measurement is the HTTP handler time.
- **NFR-4** No network calls. No telemetry. Data never leaves the machine. The app serves all scripts and styles from its own origin. No CDN.
- **NFR-5** Amounts are integers in minor units. Never floats.
- **NFR-6** A broken bank format produces a clear error, not silent bad data.
- **NFR-7** The server uses one SQLite connection. The connection sets a busy timeout of 5 seconds.

## Open questions

1. **Dedupe key.** Deferred to the version that downloads statements automatically. The Amex `Reference` is the key for that version. The 40 rows of the sample have 40 different references. Each reference is 25 characters, and the two outer characters are single quotes. Confirm the reference survives a second download of the same statement before that work starts.
2. **Credit card signs.** Amex and BMO exports differ on the sign of charges. Each profile needs a direction rule, checked against a known statement total.

## Decided

- Personal use only in version 0.1. No multi-user access. No authentication.
- One label per transaction. Many-to-many tags are not planned.
- Delete uses a tombstone: the app sets `deleted_at` and hides the row from normal views.
- Account creation is manual. The user creates an account before import.
- The import command accepts optional `--period-start` and `--period-end` arguments. The Amex file has no period column.
- An absent statement period is NULL in the database.
- The file hash has one global namespace. The `sha256` column is unique.
- Account deletion is not in scope. Account foreign keys use `RESTRICT`.
- Label deletion sets `transactions.label_id` to NULL. The label foreign key uses `ON DELETE SET NULL`.
- `external_id` has no unique index in version 0.1. The importer adds every row.
- The total omits excluded rows. The count includes excluded rows unless the filter selects one value of `excluded`.
- Net spend for one month is the sum of `-amount_minor` for rows that are not deleted and not excluded. A refund offsets spend. Rows with no label form one group.
- Version 0.1 provides one import profile: `amex_ca`.
- The app never deletes an import record or a stored raw file.

## Import profiles

### Amex Canada (`amex_ca`)

Source: online banking activity export, statement period of your choice.

| App field | Column | Note |
| --- | --- | --- |
| `posted_on` | `Date Processed` | Differs from `Date` on 28 of 40 rows. Use the processed date. |
| `transacted_on` | `Date` | Keep for reference. |
| `payee` | `Merchant` | Same as `Description` in the sample. Strip double spaces. |
| `amount_minor` | `Amount` | Charges are positive. Negate. The single payment row is negative. |
| `currency` | account | CAD. Not in the file. |
| `external_id` | `Reference` | 25 chars, wrapped in single quotes. Strip the quotes. |
| `memo` | `Additional Information` | |

Columns `Foreign Spend Amount`, `Commission`, and `Exchange Rate` are empty in the sample. Do not map them until a row has values.

`Date` parses as `%d %b %Y`. Amount has two decimals, no thousands separator.

## Out of scope for v0.1

Aggregator APIs, automatic fetch, Wealthsimple, transfers pairing, envelope budgets, charts, mobile app, multi-user, auth beyond the network, currency conversion, public internet exposure.

## Data model sketch

```
accounts(id, name, type, currency, created_at)

imports(id, account_id, file_name, stored_path, sha256, period_start, period_end,
        row_count, imported_at)

transactions(id, account_id, external_id, posted_on, transacted_on, amount_minor,
             currency, payee, memo, label_id, excluded, deleted_at,
             source_import_id, created_at, updated_at)

labels(id, name, created_at)
```

`transactions.label_id` is a single nullable key. The app puts no unique index on the transactions table, because the app adds every row of a file. The version that downloads statements automatically adds the dedupe index at that time.
