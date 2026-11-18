# Architecture

Status: implemented in version 0.2. The API contract is in `docs/api.md`.
Deployment is in `docs/deployment.md`. Development commands are in
`docs/development.md`.

## Runtime

- The server is one Go binary with an embedded React client.
- Commands: `serve`, `migrate`, `seed`, `import`, `backup`, `export`, `account`, and `user`.
- SQLite is one file in WAL mode. The server uses one connection and a busy timeout.
- Migrations are SQL files in `db/migrations/`. The binary embeds them.
- `BUDGET_DATA_DIR` defaults to `./data`. `BUDGET_ADDR` defaults to `127.0.0.1:8080`.
- `serve` applies pending migrations before it starts HTTP.

## Access and security

- Cloudflare Access guards the public URL. The server verifies the signed token.
- A verified email maps to a user. A new email gets a user record on the first visit.
- Each user has a separate set of accounts, labels, and budgets. There is no shared space.
- Any signed-in user can view the data of every user. A user can change only
  their own data.
- The app has no password and no login page.
- A mutation with an `Origin` header must have a same-origin host.
- `--dev-trust-local` lets a request with no token pass. Use it for local work only.
- The Plaid webhook is the only route without a user session. It verifies a Plaid JWT and body hash.

## Data

```text
users(id, name, created_at)
user_emails(email, user_id, created_at)
accounts(id, user_id, name, type, currency, created_at)
imports(id, account_id, file_name, stored_path, sha256, period_start,
        period_end, row_count, imported_at)
transactions(id, account_id, external_id, posted_on, transacted_on,
             amount_minor, currency, payee, memo, label_id, excluded,
             reviewed, deleted_at, source_import_id, created_at, updated_at)
labels(id, user_id, name, created_at)
budgets(label_id, amount_minor, updated_at)
plaid_items(id, user_id, plaid_item_id, status, ...)
plaid_accounts(id, item_id, plaid_account_id, account_id, ...)
plaid_sync_jobs(id, item_id, state, ...)
```

Rules:

- An account and a label belong to one user. A budget belongs to one label. A transaction inherits the user of its account.
- Account names and label names are unique for one user.
- A transaction cannot use a label of another user.
- A delete is a tombstone in `deleted_at`. Normal queries hide deleted rows.
- Money is `int64` minor units. Dates are `YYYY-MM-DD` text.
- A Plaid Item belongs to one user.
- A user may have two non-revoked Plaid Items.

## Web client

- React 19, TypeScript, React Router, and Tailwind CSS 4.
- Vite builds one JavaScript file, one CSS file, and local fonts.
- Client routes start with `/u/<user_id>`. The old paths redirect to the current user.
- The header has a user switcher. Any user can view the data of any user.
- A write for another user returns HTTP 403. The client hides or disables write controls in that view.
- Filters, paging, month, and account state live in the URL.
- The client reads and writes through the typed API client in `web/src/api/`.
- The server owns validation, totals, and business rules.
- A new transaction has `reviewed = 0`. The review page reads that set and sets `reviewed = 1`.
- The review page can exclude a row. An excluded row leaves the queue and the totals.
- The import page is hidden. The import API stays as a fallback.

## Import

- The app reads one CSV file with the selected bank profile.
- It hashes the raw bytes and refuses a duplicate hash.
- It parses and validates every row before it writes data.
- It copies the raw file into `imports/`, then writes the import and rows in one transaction.
- A row error stops the import. The database keeps no partial statement.
- Version 0.2 has the `amex_ca` profile. Wealthsimple CSV import stays for Invest and Trade.

## Plaid

- The app supports RBC, Amex Canada, and Wealthsimple Cash.
- A Link creates one fresh app account for each selected bank account.
- The app uses `/transactions/sync` with a cursor. It does not call `/transactions/refresh`.
- Pending rows stay visible and update in place.
- A user label, exclusion, deletion, or edit survives a sync.
- The app stores access tokens with AES-256-GCM. The key stays outside the database.
- One worker in `serve` uses `plaid_sync_jobs` and partial unique indexes.
- A webhook queues a sync. A timer also checks each Item on an interval.
- An unlink removes the Item at Plaid, wipes the token, and keeps the local accounts and rows.
- A non-CAD account or row needs review before it enters totals.
- Investments are not supported. CSV import stays the fallback.
- Plaid is disabled by default with `BUDGET_PLAID_ENABLED=0`.

## Verification

- Unit tests cover the domain, CSV parser, Plaid client, cipher, service, and worker.
- Database tests use a temporary SQLite file and the real migrations.
- API and web tests use `httptest`.
- Client tests use Vitest and Testing Library.
- Run `npm run typecheck`, `npm test`, `go test ./...`, and `go vet ./...` before a merge.
- A benchmark measures 100 rows from 10,000.
