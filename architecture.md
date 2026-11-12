# Architecture

Status: accepted v0.2. Scope: version 0.1. The API contract is in `docs/api.md`.

## Context

Budget is a single-user app. The server owns the data and the rules. A browser client uses HTTP. A future desktop client can use the same JSON API.

The deployment is one Go binary and one data directory. There is one server process.

## Runtime and configuration

- The server uses Go and builds one binary.
- Commands: `serve`, `migrate`, `import`, `backup`, and `export`. Helper commands: `account add`, `account list`, and `import list`.
- `BUDGET_DATA_DIR` defaults to `./data`. `BUDGET_ADDR` defaults to `127.0.0.1:8080`. Flags override the environment.
- `serve` applies pending migrations, then starts HTTP. It binds localhost by default. The user can bind a LAN or Tailscale address.
- SQLite is one file in WAL mode. The server uses one connection and a busy timeout of 5 seconds. Migrations are SQL files in `db/migrations/` and are embedded in the binary.

## HTTP and security

- The router is `chi`.
- `/api/v1` is the JSON contract for all clients.
- The HTML and HTMX routes are private to the web client. They are not a contract.
- The app has no authentication. Access control comes from the bind address and the tailnet.
- A mutation with an `Origin` header must have a same-origin host. A mismatch returns HTTP 403. A request with no `Origin` is allowed for command-line clients.
- For a tailnet, the service binds the Tailscale address and localhost. Optional HTTPS uses Tailscale Serve on a free port in front of the localhost bind.

## Data directory

```text
data/
  budget.db
  imports/     copied raw CSV files
  backups/     database backups
```

The app never writes to the network. `backup` uses `VACUUM INTO` and can run while `serve` runs.

## Data model

```text
accounts(id, name, type, currency, created_at)
imports(id, account_id, file_name, stored_path, sha256, period_start,
        period_end, row_count, imported_at)
transactions(id, account_id, external_id, posted_on, transacted_on,
             amount_minor, currency, payee, memo, label_id, excluded,
             deleted_at, source_import_id, created_at, updated_at)
labels(id, name, created_at)
budgets(label_id, amount_minor, updated_at)
```

Rules:

- `accounts.name` and `labels.name` are unique with `COLLATE NOCASE`.
- `accounts.type` is `chequing`, `savings`, or `credit_card`. Currency has three letters.
- `imports.sha256` is unique. Account foreign keys use `RESTRICT`.
- `transactions.label_id` uses `ON DELETE SET NULL`.
- `budgets.label_id` is the primary key and uses `ON DELETE CASCADE`. The amount is zero or more.
- Delete is a tombstone in `deleted_at`. Normal queries hide deleted rows.
- No unique index exists on transactions or on `external_id` in version 0.1.

Money is `int64` minor units. Dates are `YYYY-MM-DD` text. Timestamps are RFC 3339 UTC text.

## Import

- Each bank format has one profile. Version 0.1 has `amex_ca`.
- The import command reads the file, hashes the raw bytes, checks `imports.sha256`, parses every row, and validates every row. It does these steps before it writes data.
- The command copies the raw file into `imports/`, then writes the import record and all transaction rows in one database transaction.
- If the transaction fails, the command removes the copied file. The database keeps no partial statement.
- A duplicate hash stops the import with the file, account, short hash, and first import date.
- The period is optional. The database stores NULL when the user omits it.
- Row dedupe is not present. A later automatic download version adds it.
- A completed statement period ends before today. The dashboard uses these periods for its selector.
- Budgets are monthly amounts per label. The dashboard multiplies the amount by the calendar months in the selected period.
- Dashboard totals do not convert currency. The user must keep one currency across the accounts that feed one dashboard.

## Web client

- Pages use Go `html/template` and HTMX. Tailwind CSS defines the visual design.
- CSS is generated from the templates and committed. The binary embeds templates and static files. The app uses no CDN.
- Pages: dashboard, transactions, labels, budgets, accounts, monthly report, and imports.
- The dashboard defaults to the latest completed statement period. It shows cash flow, expenses by label, budget status, top merchants, and recent transactions.
- Transactions support filters, paging, totals, label changes, exclude, create, edit, and delete.
- HTMX requests return partials for row and table updates.

## Repository layout

```text
cmd/budget/          Command-line entry point
internal/config/     Configuration
internal/db/         SQLite access, migrations, and queries
internal/domain/     Models and business rules
internal/importer/   CSV profiles and import logic
internal/api/        JSON API
internal/web/        HTML and HTMX handlers
db/migrations/       SQL migrations
web/                 Templates, styles, generated CSS, and HTMX
deploy/              systemd user unit
scripts/             Service start helper
docs/                API contract, review, QA report, and task notes
```

## Dependencies

- `github.com/go-chi/chi` for routing.
- `modernc.org/sqlite` for the pure Go SQLite driver.

## Testing

Unit tests cover the domain and the Amex parser. Database tests use a temporary SQLite file and the real migrations. API and web tests use `httptest`. An integration test covers import, duplicate refusal, labels, and the web pages. A benchmark measures 100 rows from 10,000.

Run `go test ./...` and `go vet ./...` before a merge. The current results are in `docs/qa-report.md`.

## Future

Automatic download reuses the import profiles and adds row dedupe. The JSON API stays versioned for the web client and a future desktop client. The binary stays self-contained for self-hosted distribution.
