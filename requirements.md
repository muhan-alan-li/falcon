# Requirements

Status: accepted v0.3. Scope: version 0.1. The API contract is in `docs/api.md`.

## Purpose

Budget is a budgeting app for one household. It runs on a home server or a personal computer. It imports bank CSV files, stores transactions in SQLite, and lets each user review and label transactions. The browser client uses TypeScript and React. The client reads and writes through the JSON API.

Data stays on the machine. The app has no cloud service. Cloudflare Access guards the public URL. Each user has a personal space. The household has one shared space.

## Definitions

- **Account:** a bank or card account with one currency.
- **Statement:** one CSV file for one account and one period.
- **Transaction:** one money movement on one account.
- **Label:** a name that groups transactions. Labels are the base for budget categories.
- **Budget:** a monthly spending limit for one label.
- **Statement period:** the start and end date of one import.
- **Import:** one recorded CSV file and its metadata.
- **User:** one person who signs in with one or more email addresses.
- **Space:** a group of accounts, labels, and budgets. A space is personal or shared.
- **Web client:** the browser application that reads and writes through the JSON API.

## Import

- **IMP-1** The user runs one command with a CSV file, an account, and a bank profile. The user can add an optional statement period.
- **IMP-2** The app records each file by its SHA-256 hash and refuses the same content twice. The hash covers the raw bytes and runs before the parse. The check runs before any write. The error names the file, the account, the first 12 hash characters, and the date of the first import.
- **IMP-3** The app adds every row. It does not compare rows with the database. The user removes duplicate rows by hand.
  - The user selects a past end date for each download. The bank then posts no new rows for that period.
  - Row dedupe starts with automatic download, in a later version.
  - A corrected row arrives as a new row. The user removes the old row.
- **IMP-4** An import is all or nothing. On a row error, the app stops and prints the file, line, and reason. The database keeps no partial statement.
- **IMP-5** The app copies the raw file into the data directory. It records the file name, stored path, hash, account, period, row count, and time.
- **IMP-6** The app lists all transactions, newest first. Each row shows its source import. The web list shows one page of rows. The user selects the page size: best fit (default), 5, 10, or 20 rows. Best fit uses the viewport and stays between 5 and 50 rows. SQL supplies the total.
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
- **RPT-3** The user can see net spend per label for one month on the dashboard. Net spend is the sum of -amount_minor for rows that are not deleted and not excluded. A refund offsets spend. Rows with no label form one group.

## Web client

- **WEB-1** The browser client uses TypeScript and React. The server sends one HTML document and the built client assets from its own origin.
- **WEB-2** The client reads and writes only through `/api/v1`. The client never opens the SQLite file.
- **WEB-3** The client keeps the transaction filters, the paging offset, the selection mode, the dashboard month, and the dashboard account in the URL. A reload keeps the view.
- **WEB-4** The client shows a notice when an API request fails. A form keeps the user input after an error.
- **WEB-5** The client asks for confirmation before it deletes a transaction, a selection, or a label.
- **WEB-6** The client has these pages: dashboard, transactions, transaction form, setup, and imports.
- **WEB-7** The client uses no third-party network resource. All scripts, styles, and fonts come from the server origin.

## Dashboard

- **DASH-1** The dashboard shows the latest month with included transactions by default. A month uses the calendar month. The user can select any month.
- **DASH-2** The dashboard shows money in, money out, net, daily average, transaction count, and charge count.
- **DASH-3** The dashboard shows net spend by label with the share of total net spend, the monthly budget, and the remaining or over-budget amount.
- **DASH-4** The dashboard shows total monthly budget, net spend in budgeted labels, net spend in labels without a budget, and the count and amount over budget.
- **DASH-5** The dashboard shows the top three merchants by charges.
- **DASH-6** Version 0.1 does not convert currencies. Dashboard totals assume one currency.
- **DASH-7** The dashboard can filter by account. The budget comparison is hidden when one account is selected.

## Budgets

- **BUD-1** The user can set or clear one monthly budget for each label.
- **BUD-2** The monthly budget applies to the selected calendar month.
- **BUD-3** The budget comparison uses net spend. Net spend is the sum of -amount_minor for rows that are not deleted and not excluded. A refund offsets spend.
- **BUD-4** The app compares budget spend per label. The app does not roll unused budget into the next month.

## Accounts

- **ACC-1** The user can create an account with a name, type (chequing, savings, credit card), and currency. Account creation is manual.
- **ACC-2** Every transaction belongs to one account and inherits its currency. Account deletion is not in scope.

## Users and spaces

- **SPC-1** The server maps each verified email address to one user. A user can have more than one email address.
- **SPC-2** Each user has one personal space. All users are members of one shared space.
- **SPC-3** An account, a label, and a budget belong to exactly one space. A transaction belongs to the space of its account.
- **SPC-4** A user sees only the spaces of that user. A request for another space returns HTTP 404.
- **SPC-5** An account name and a label name are unique inside one space. The same name can exist in two spaces.
- **SPC-6** A personal account cannot use a shared label. A shared account cannot use a personal label.
- **SPC-7** The client keeps the active space in the URL. A reload keeps the space. The header has a space switcher.

## Data safety

- **DAT-1** The user can export all transactions to CSV. The default export omits deleted rows. A flag includes them.
- **DAT-2** The user can back up the database with one command while the app runs. The backup uses `VACUUM INTO`.

## Non-functional

- **NFR-1** Household use: two users and one server process. The server binds to localhost by default. The user can bind a LAN or Tailscale address. Cloudflare Access verifies the user, or the bind address limits access. A browser mutation with an `Origin` header must have a same-origin host.
- **NFR-2** Go server. React and TypeScript client. SQLite in WAL mode.
- **NFR-3** An API response for 100 transactions from a set of 10,000 completes in under one second. The measurement is the HTTP handler time.
- **NFR-4** No network calls, no telemetry, and no CDN. The app serves all scripts and styles from its own origin. The Go binary embeds the built client.
- **NFR-5** Amounts are integers in minor units. Never floats.
- **NFR-6** A broken bank format gives a clear error, not silent bad data.
- **NFR-7** The server uses one SQLite connection with a busy timeout of 5 seconds.
- **NFR-8** The client build uses the locked Node packages in `package-lock.json`. The server does not need Node at run time.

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

Envelope budgets with rollover, charts, transfers, a mobile app, more than two users, currency conversion, and public internet exposure are out of scope. Per-member permissions and a split of shared expenses are also out of scope.
