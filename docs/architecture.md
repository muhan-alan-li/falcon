# Architecture

The API contract is in `api.md`. Deployment is in `deployment.md`. Local
commands are in `development.md`.

## Layout

The packages point one way. A package never imports a package above it.

```text
cmd/budget           composition, flags, CLI commands
internal/api         HTTP: routes, auth, scope checks, JSON
internal/plaid/sync  background worker for Plaid jobs
internal/plaid       Plaid API client, link flow, sync, webhook
internal/importer    CSV readers and the import path
internal/classify    global text classifier and its worker
internal/db          SQLite store, one file for each table group
internal/web         embedded build output
internal/access      Cloudflare Access token check
internal/httpx       origin and header middleware
internal/domain      models, errors, validation, money
internal/config      environment and flags
db/migrations        schema, embedded
```

Rules:

- `internal/api` holds no SQL. `internal/db` holds no HTTP.
- `internal/db` maps a SQLite error to a `domain` error. The API layer maps a
  `domain` error to a status code. `writeError` is that one place.
- A handler composes: it checks scope, decodes the body, calls one store or
  service method, and writes the response.
- The Plaid worker talks to `plaid.Service` for the sync and to `db.Store` for
  the job queue. It does not reach into a service field.

## Runtime

- One Go binary with an embedded React client.
- Commands: `serve`, `migrate`, `seed`, `import`, `backup`, `export`,
  `account`, `user`, `plaid sync`, and `version`.
- SQLite is one file in WAL mode. The server uses one connection and a busy
  timeout.
- Migrations are SQL files in `db/migrations/`. The binary embeds them. `serve`
  applies pending migrations before it opens the port.
- `BUDGET_DATA_DIR` defaults to `./data`. `BUDGET_ADDR` defaults to
  `127.0.0.1:8080`.
- `serve` refuses to start on a non-loopback address, unless the access guard
  is on and `--dev-trust-local` is off. Cloudflare Tunnel is the one way in.

## Access

The README lists the three checks. These are the rules behind them:

- A token without an `email` claim gets HTTP 401. Cloudflare issues such tokens
  to service tokens and mTLS clients. The app admits people only. It never
  falls back to the development user for a verified token.
- The token must name this team as the issuer, be signed with RS256, and use a
  key of at least 2048 bits.
- An empty `BUDGET_ALLOWED_EMAILS` stops the server, unless dev-trust is on.
- `BUDGET_CONNECTIONS_EMAILS` selects the Connections view. Other users see the Import view. Both views read the same data.
- A request never creates a user. Provisioning is an explicit operator step.
- `--dev-trust-local` lets a request with no token pass. Use it for local work
  only.
- The Plaid webhook is the only route without a user session. It verifies a
  Plaid JWT and body hash. It is registered outside the user group.
- Any signed-in user can view the data of every user. Writes are private. The
  app writes one log line when a user reads the data of another user.
- A mutation with an `Origin` header must have a same-origin host.
- Every response carries `frame-ancestors 'none'`, `X-Frame-Options: DENY`,
  `nosniff`, and `Referrer-Policy: no-referrer`. A JSON response also carries
  `Cache-Control: no-store`.
- A JSON body is limited to 1 MiB. A CSV or PDF upload to 64 MiB. A bulk delete to
  1000 ids.
- The data directory is `0700`. The database, the backups, and the stored
  statements are `0600`.
- The app has no password and no login page.

## Data

The migrations in `db/migrations/` are the schema. The tables are `users`,
`user_emails`, `accounts`, `imports`, `transactions`, `labels`, `budgets`,
`plaid_items`, `plaid_accounts`, and `plaid_sync_jobs`. Read `0001` and the
later files for the columns.

Rules:

- An account and a label belong to one user. A label has a kind: `out` for money
  out or `in` for money in. A budget belongs to one money out label. A
  transaction inherits the user of its account.
- An account name and a label name are unique for one user.
- A manual account has an empty format. It holds hand-entered transactions. A
  CSV or PDF import into a manual account returns a clear error.
- An import is unique per account and file hash. Two accounts can import the
  same file.
- A transaction cannot use a label of another user.
- A delete is a tombstone in `deleted_at`. Normal queries hide deleted rows.
- An excluded transaction stays visible and leaves the totals.
- A label delete keeps its transactions and sets their `label_id` to null.
- Money is `int64` minor units. Money out is negative. Never floats. Dates are
  `YYYY-MM-DD` text.
- A Plaid Item belongs to one user. A user may have `BUDGET_PLAID_MAX_ITEMS`
  non-revoked Items. The default is 2.

## Behaviour

- The transaction list is newest first. The user selects the page size.
- A new transaction starts unreviewed. The review page shows the unreviewed rows
  of the viewed user in a carousel. The user edits the payee and the label,
  then swipes the card up or presses Mark reviewed.
- The review page creates and renames labels and sets the monthly budget of each
  label. It can exclude a row. An excluded row leaves the queue and the totals.
- The user sets or clears one monthly budget for each label. It applies to the
  selected calendar month. The comparison uses net spend, so a refund offsets
  spend. The app does not roll unused budget forward.
- The dashboard shows the latest month with included rows. The user can select a
  month and filter by account. A single account hides the budget comparison.
- The chart area has two pages. Money out shows spend by label with budgets.
  Money in shows income by label. The pages use labels of the matching kind.
  Unlabeled rows split by the sign of the amount.
- The dashboard shows money in, money out, net, daily average, row count, charge
  count, net spend by label with the budget and the remaining or over amount,
  the budget total, spend in labels without a budget, the count over budget, and
  the top three merchants by charges.
- The dashboard does not convert currency. The user keeps one currency per
  dashboard. It includes pending rows by default and shows a note. A
  `needs_review` row does not enter a total.
- The app exports all transactions to CSV. The default export omits deleted
  rows.
- The app backs up the database with one command while the app runs.
- The client loads only same-origin assets, and the Plaid Link script when Plaid
  is enabled. The browser never receives an access token.
- A 100-row API response from 10,000 rows completes in under one second.

## Web client

- React 19, TypeScript, React Router, and Tailwind CSS 4.
- Vite builds one JavaScript file, one CSS file, and local fonts.
- Client routes start with `/u/<user_id>`. The old paths redirect to the current
  user.
- The header has a user switcher. Any user can view the data of any user.
- The client hides or disables a write control in the view of another user. The
  server still returns HTTP 403 for such a write.
- Filters, paging, month, and account state live in the URL.
- The client reads and writes through the typed API client in `web/src/api/`.
- The server owns validation, totals, and business rules.
- The import page is hidden for users with Connections. It accepts CSV and PDF
  uploads.

## Import

- The app reads one CSV file with the selected profile. Profiles: `amex_ca` and
  `wealthsimple_ca`. The parser reads quoted fields that contain newlines.
- It hashes the raw bytes and refuses a duplicate hash for the same account.
- It parses and validates every row before it writes data.
- It copies the raw file into `imports/<account_id>/`, then writes the import
  and the rows in one transaction.
- A row error stops the import. The database keeps no partial statement. The
  error names the file, line, and reason.
- The app adds every row and does not dedupe. The user removes a duplicate by
  hand.
- The import API calls `scripts/import_rbc_pdf.py` for PDF uploads. The script
  reads the statement with `pdftotext`, writes CSV with the `amex_ca` columns,
  and runs the Go `budget import` CLI. The Go importer still owns the database
  write. This is a temporary bridge until a Go PDF reader exists.

### Amex Canada profile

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

## Label generation

- Label generation is off by default with `BUDGET_CLASSIFY_ENABLED=0`. Set
  `BUDGET_CLASSIFY_THRESHOLD` to change the minimum score. The default is 0.50.
- The classifier is global and in process. It uses TF-IDF vectors and one
  centroid for each label name and money direction. It needs no API key.
- Training rows are all labeled transactions with `excluded = 0`,
  `needs_review = 0`, and no delete marker. Rows sent for labeling are
  unlabeled, so a wrong label cannot enter the training set.
- The model stays in memory. The service rebuilds it when the training rows
  change.
- One worker drains an in-memory channel. Jobs are not saved. A restart drops
  pending jobs, and the user can run the action again.
- Import queues the new row ids. The transactions page has a "Generate labels"
  bulk action, and the transaction card has a "Generate label" action for an
  unlabeled row. The overview breakdown opens the same card. All label requests
  use `POST /api/v1/transactions/generate-labels`.
- The worker sets a label only when the score reaches the threshold and the
  user owns a label with the predicted name and kind. It never creates a label
  and it never changes a label set by a user.

## Plaid

- The app supports RBC, Amex Canada, and Wealthsimple Cash.
- A Link creates one fresh app account for each selected bank account and
  requests 90 days of history.
- The app uses `/transactions/sync` with a cursor. It does not call
  `/transactions/refresh`.
- Pending rows stay visible and update in place.
- A user label, exclusion, deletion, or edit survives a sync.
- The app skips a transaction before the account start date.
- The app stores access tokens with AES-256-GCM. The key stays outside the
  database.
- One worker in `serve` drains `plaid_sync_jobs` with partial unique indexes.
  A webhook queues a sync. A timer also checks each Item every
  `BUDGET_PLAID_SYNC_INTERVAL`.
- An unlink removes the Item at Plaid, wipes the token, and keeps the local
  accounts and rows. The user can reconnect an Item.
- A non-CAD account or row needs review before it enters totals. The app skips
  an investment account with a clear message.
- The app shows the last bank check, the last import, and the last sync error.
- Investments are not supported. File import stays the fallback.
- Plaid is disabled by default with `BUDGET_PLAID_ENABLED=0`.

## Out of scope

Envelope budgets with rollover, charts, transfers, a mobile app, more than two
users, currency conversion, and public internet exposure. Per-member
permissions and a split of shared expenses. A BMO profile needs its own sign
rule. File import stays for accounts outside Plaid and for Wealthsimple Invest
and Trade.
