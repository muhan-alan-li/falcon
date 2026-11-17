# Architecture

Status: accepted v0.3. Scope: version 0.1. The API contract is in `docs/api.md`.

## Context

Budget is a small multi-user app for one household. The server owns the data and the rules. A browser client uses HTTP. A future desktop client can use the same JSON API.

The deployment is one Go binary and one data directory. There is one server process. Two users share the deployment. Each user has a personal space. One shared space holds the data of the household.

## Runtime and configuration

- The server uses Go and builds one binary.
- Commands: `serve`, `migrate`, `seed`, `import`, `backup`, and `export`. Helper commands: `account add`, `account list`, `space list`, and `import list`.
- `account add`, `import`, and `export` take a `--space` name. The account name can repeat in different spaces.
- `BUDGET_DATA_DIR` defaults to `./data`. `BUDGET_ADDR` defaults to `127.0.0.1:8080`. Flags override the environment.
- `serve` applies pending migrations, then starts HTTP. It binds localhost by default. The user can bind a LAN or Tailscale address.
- SQLite is one file in WAL mode. The server uses one connection and a busy timeout of 5 seconds. Migrations are SQL files in `db/migrations/` and are embedded in the binary.

## HTTP and security

- The router is `chi`.
- `/api/v1` is the JSON contract for all clients.
- The React client uses `/api/v1` for all data. Client routes are private to the web client. They are not a contract.
- The server sends `index.html` for a client route. It sends HTTP 404 for a missing asset under `/assets/`.
- The app has no passwords and no login page. Access control comes from Cloudflare Access when the tunnel serves the app, and from the bind address otherwise.
- When `--cf-team` and `--cf-aud` are set, `serve` requires a valid Cloudflare Access token in `Cf-Access-Jwt-Assertion` on every request. A request without a valid token returns HTTP 401.
- The server maps the token email to a user. One user can have more than one email. An unknown email creates a user with a personal space.
- `--dev-trust-local` lets a request with no token pass. `--dev-user` names the user for that request. Both are development flags. Never enable them on the public service.
- The `budget` CLI commands read the database directly. They need no token.
- A mutation with an `Origin` header must have a same-origin host. A mismatch returns HTTP 403. A request with no `Origin` is allowed for command-line clients.
- For a tunnel, the service binds localhost only. `cloudflared` forwards `budget.example.com` to the localhost bind. The setup is in `docs/deployment.md`.

## Web client

- The client uses React 19 and TypeScript. Vite builds the client.
- The client is a single-page application. React Router maps the URL to a page.
- Pages: dashboard, transactions, transaction form, setup, and imports.
- Client routes start with `/s/<space_id>`. The old paths redirect to the first space of the user.
- The header has a space switcher. A switch keeps the current page.
- A read request sends `space_id`. The server returns HTTP 404 for a foreign space.
- The client reads and writes through a typed API client in `web/src/api/`. The client holds no database access.
- The server owns validation, totals, and business rules. The client formats money and dates for display.
- The transaction filters, paging offset, selection mode, dashboard month, and dashboard account live in the URL query. A reload keeps the view.
- The transactions page uses best-fit paging by default. It measures the viewport and keeps between 5 and 50 rows. The user can select 5, 10, or 20 rows.
- The client shows a notice for a failed request. A form keeps the user input after an error.
- The client asks for confirmation before it deletes a transaction, a selection, or a label.
- The client sends `POST`, `PATCH`, `PUT`, and `DELETE` requests to the API. The server has no HTML form routes.
- Tailwind CSS 4 defines the visual design. The client imports one CSS file. The build writes hashed assets to `web/dist/assets/`.
- The app uses no CDN. The fonts are local files in `web/src/assets/fonts/`.

## Build and assets

- `npm run build` runs the TypeScript check and writes `web/dist`.
- `make build` runs `npm run build`, then `go build`.
- The repository does not track `web/dist`. `//go:embed` needs the directory, so run `make web-install` once and `make build` before the first Go build.
- The server serves `/assets/*` with `Cache-Control: public, max-age=31536000, immutable`.
- The server serves `index.html` with `Cache-Control: no-store`.
- Vite writes one JavaScript file and one CSS file. A content hash is part of each file name.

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
users(id, name, created_at)
user_emails(email, user_id, created_at)
spaces(id, kind, name, created_at)
space_members(space_id, user_id)
accounts(id, space_id, name, type, currency, created_at)
imports(id, account_id, file_name, stored_path, sha256, period_start,
        period_end, row_count, imported_at)
transactions(id, account_id, external_id, posted_on, transacted_on,
             amount_minor, currency, payee, memo, label_id, excluded,
             deleted_at, source_import_id, created_at, updated_at)
labels(id, space_id, name, created_at)
budgets(label_id, amount_minor, updated_at)
```

Rules:

- `users.name` is not unique. `user_emails.email` is unique with `COLLATE NOCASE`.
- `spaces.kind` is `personal` or `shared`. `spaces.name` is unique with `COLLATE NOCASE`.
- Each user is a member of one personal space and every shared space.
- An account name and a label name are unique inside one space, with `COLLATE NOCASE`.
- `accounts.type` is `chequing`, `savings`, or `credit_card`. Currency has three letters.
- `imports.sha256` is unique. Account foreign keys use `RESTRICT`.
- `transactions.label_id` uses `ON DELETE SET NULL`.
- `budgets.label_id` is the primary key and uses `ON DELETE CASCADE`. The amount is zero or more.
- A transaction inherits its space from its account. The `transactions` table has no `space_id`.
- A read takes `space_id`. A missing value uses the personal space of the caller.
- A foreign space returns HTTP 404. A personal account cannot use a shared label.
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
- The dashboard uses the calendar month. A transaction belongs to a month by `posted_on`.
- A statement period that spans two months is split by the posted date of each transaction.
- The Imports page keeps the statement period as import history.
- A monthly budget applies to the selected month.
- The dashboard can filter by account.
- The budget comparison is hidden when one account is selected.
- Dashboard totals do not convert currency. The user must keep one currency across the accounts that feed one dashboard.
- Each read uses one space. The server does not mix the spaces of one dashboard.

## Repository layout

```text
cmd/budget/          Command-line entry point
internal/config/     Configuration
internal/db/         SQLite access, migrations, users, spaces, and queries
internal/domain/     Models and business rules
internal/importer/   CSV profiles and import logic
internal/api/        JSON API
internal/web/        Client delivery and static file handler
db/migrations/       SQL migrations
web/assets.go        Embed of the built client
web/src/             React and TypeScript sources
web/src/index.css    Tailwind entry and design tokens
web/dist/            Built client (not tracked)
deploy/              systemd user unit
scripts/             Service start helper
docs/                API contract, review, QA report, and task notes
```

## Dependencies

- `github.com/go-chi/chi` for routing.
- `modernc.org/sqlite` for the pure Go SQLite driver.
- React and React DOM for the client.
- React Router for client routes.
- TypeScript and Vite for the client build.
- Tailwind CSS 4 for styles.
- Vitest and Testing Library for client tests.

The app calls no network service at run time. It loads no asset from a CDN.

## Testing

Unit tests cover the domain and the Amex parser. Database tests use a temporary SQLite file and the real migrations. API and web tests use `httptest`.

The web tests cover these rules:

- A client route returns `index.html`.
- A missing asset returns HTTP 404.
- An API path does not pass through the client handler.
- The client assets have a long cache and a content hash.

The integration test covers import, duplicate refusal, labels, the JSON API, and client delivery. The database and API tests cover the space boundary and a foreign-space 404. A benchmark measures 100 rows from 10,000.

The client tests use Vitest and Testing Library. They cover money parsing, filter encoding, period labels, the dashboard render, the transactions render, and the space switcher.

Run `npm run typecheck`, `npm test`, `go test ./...`, and `go vet ./...` before a merge. Run `make bench` for the performance result. The current results are in `docs/qa-report.md`.

## Future

Automatic download reuses the import profiles and adds row dedupe. The JSON API stays versioned for the web client and a future desktop client. The binary stays self-contained for self-hosted distribution.
