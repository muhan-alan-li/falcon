# Requirements

Status: implemented in version 0.2. The API contract is in `docs/api.md`.
The architecture is in `architecture.md`.

## Product

Budget is a budgeting app for one household. It runs on a home server.
It links supported banks with Plaid and keeps CSV import as a fallback. It
stores transactions in SQLite. It serves a React web client. Each user has a
separate set of accounts, labels, and budgets. Any signed-in user can view the
data of every user. A user can change only their own data. There is no shared
space.

## Import

- **IMP-1** The user imports one CSV file into one account. The period is optional.
- **IMP-2** The app hashes the raw file. A duplicate hash stops the import.
- **IMP-3** The app adds every row. It does not dedupe rows. The user removes a duplicate by hand.
- **IMP-4** An import is all or nothing. A row error names the file, line, and reason.
- **IMP-5** The app copies the raw file and records its name, path, hash, account, period, and row count.
- **IMP-6** The transaction list is newest first. The user selects the page size. Best fit is the default.
- **IMP-7** The parser reads quoted fields that contain newlines.
- **IMP-8** Amounts are signed minor units. Money out is negative.

## Transactions

- **TXN-1** The user creates a transaction with an account, date, amount, currency, payee, memo, and optional label.
- **TXN-2** The user edits any writable field.
- **TXN-3** A delete sets a tombstone. Normal views hide the row.
- **TXN-4** An excluded transaction stays visible and leaves the totals.
- **TXN-5** A label is optional. The user can set or clear it.
- **TXN-6** A label name is unique for one user.
- **TXN-7** A label delete keeps its transactions and clears their label.

## Review

- **REV-1** A new transaction starts unreviewed.
- **REV-2** The review page shows all unreviewed transactions of the viewed user in a carousel.
- **REV-3** The user edits the payee and the label, then swipes the card up or presses Mark reviewed.
- **REV-4** The review page creates and renames labels and sets the monthly budget of each label.
- **REV-5** The CSV import page is hidden. The import API stays as a fallback.
- **REV-6** The user can exclude a transaction from the review page. An excluded transaction leaves the review queue and the totals.

## Dashboard

- **DASH-1** The dashboard shows the latest month with included rows. The user can select a month.
- **DASH-2** It shows money in, money out, net, daily average, row count, and charge count.
- **DASH-3** It shows net spend by label, the budget, and the remaining or over-budget amount.
- **DASH-4** It shows the budget total, spend in budgeted labels, spend in labels without a budget, and the count over budget.
- **DASH-5** It shows the top three merchants by charges.
- **DASH-6** It does not convert currency. The user keeps one currency per dashboard.
- **DASH-7** It can filter by account. A single account hides the budget comparison.
- **DASH-8** It includes pending rows by default and shows a note. A `needs_review` row does not enter a total.

## Budgets

- **BUD-1** The user sets or clears one monthly budget for each label.
- **BUD-2** The budget applies to the selected calendar month.
- **BUD-3** The comparison uses net spend. A refund offsets spend.
- **BUD-4** The app does not roll unused budget into the next month.

## Accounts and users

- **ACC-1** A Plaid link creates an account. The app does not create accounts by hand.
- **ACC-2** A transaction belongs to one account and inherits its currency.
- **USR-1** A verified email maps to one user. A user can have more than one email.
- **USR-2** Each user has a separate set of accounts, labels, and budgets. There is no shared space.
- **USR-3** An account and a label belong to one user. A budget belongs to one label. A transaction inherits the user of its account.
- **USR-4** Any signed-in user can view the data of every user.
- **USR-5** A user can change only their own data. A write for another user returns HTTP 403.
- **USR-6** An account name and a label name are unique for one user.
- **USR-7** A transaction cannot use a label of another user.
- **USR-8** The viewed user is in the URL. The header has a user switcher.
- **USR-9** A Plaid Item belongs to one user. The owner can manage it.

## Data safety

- **DAT-1** The user exports all transactions to CSV. The default export omits deleted rows.
- **DAT-2** The user backs up the database with one command while the app runs.
- **DAT-3** An unlink removes the Plaid token and keeps the local accounts and transactions.
- **DAT-4** The app stores a Plaid access token with AES-256-GCM and a key version.
- **DAT-5** A Link requests 90 days of history.

## Non-functional

- **NFR-1** The app supports two users and one server process. The server binds to localhost by default.
- **NFR-2** The server uses Go. The client uses React and TypeScript. The database uses SQLite in WAL mode.
- **NFR-3** A 100-row API response from 10,000 rows completes in under one second.
- **NFR-4** The client loads only same-origin assets and the Plaid Link script when Plaid is enabled.
- **NFR-5** Amounts are integers in minor units. Never floats.
- **NFR-6** A broken bank format gives a clear error.
- **NFR-7** The server uses one SQLite connection and a 5-second busy timeout.
- **NFR-8** The client build uses the locked Node packages. The server does not need Node at run time.
- **NFR-9** The app calls Plaid only from the server. The browser never receives an access token.
- **NFR-10** The webhook verifies the Plaid signature and body hash.
- **NFR-11** Plaid checks for transactions one to four times per day. The app does not promise a faster check.

## Plaid

- **PLN-1** A user links RBC, Amex Canada, or Wealthsimple Cash with Plaid Link.
- **PLN-2** The app creates a fresh account for each selected bank account.
- **PLN-3** The app syncs added, modified, and removed transactions.
- **PLN-4** The app shows a pending row and updates it in place when it posts.
- **PLN-5** A user label, exclusion, deletion, or edit survives a sync.
- **PLN-6** The app skips a transaction before the account start date.
- **PLN-7** The user can reconnect and unlink an Item. Unlink keeps the transactions.
- **PLN-8** A webhook with a bad signature has no effect.
- **PLN-9** The app shows the last bank check, the last import, and the last sync error.
- **PLN-10** A review row does not enter a total.
- **PLN-11** CSV import stays as a fallback.
- **PLN-12** The app accepts a CAD account. A foreign-currency row needs a CAD amount before it enters totals.
- **PLN-13** The app skips an investment account with a clear message.
- **PLN-14** The app does not call `/transactions/refresh`.
- **PLN-15** A user may have two non-revoked Plaid Items.

## Amex Canada profile

Profile name: `amex_ca`. Source: the online banking activity export.

| App field | Column | Rule |
| --- | --- | --- |
| `posted_on` | `Date Processed` | Parse `02 Jan 2006`. |
| `transacted_on` | `Date` | Parse `02 Jan 2006`. |
| `payee` | `Merchant` | Remove repeated spaces. |
| `amount_minor` | `Amount` | Negate. Charges are positive in the file. |
| `currency` | account | CAD. |
| `external_id` | `Reference` | Remove the outer single quotes. |
| `memo` | `Additional Information` | |

## Future

CSV import stays for accounts outside Plaid and for Wealthsimple Invest and
Trade. A BMO profile needs its own sign rule. Envelope budgets with rollover,
charts, transfers, a mobile app, more than two users, currency conversion, and
public internet exposure are out of scope. Per-member permissions and a split
of shared expenses are also out of scope.
