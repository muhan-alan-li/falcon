# Architecture

Status: accepted draft v0.2. This document records the architecture decisions for the Budget project.

Version 0.2 adds the API contract, the configuration contract, the security rule for browser mutations, and the test strategy. The API contract is in `docs/api.md`.

## 1. Context

Budget is a single-user budgeting app. The user runs the app on a home server or on a personal computer.

Version 0.1 ingests bank CSV exports, stores transactions in SQLite, and supports review and labels. The app keeps all data on the local machine.

This architecture supports a future distributable, self-hosted product and future client types.

## 2. Goals

- Keep deployment simple: one server process and one data directory.
- Keep data local: one SQLite file and local file storage for raw imports.
- Support a server-client model: the server owns data and rules.
- Support more than one client: a web client now and a desktop client later.
- Keep the user interface flexible: CSS defines visual design.

## 3. System shape

The system uses a server-client model.

- **Server:** The server stores data, applies business rules, and exposes HTTP interfaces.
- **Web client:** The web client runs in a browser and communicates with the server over HTTP.
- **Desktop client (future):** A desktop client can communicate with the same server over HTTP.

The server process owns the SQLite database. Clients do not open the SQLite file directly.

## 4. Server

### 4.1 Runtime

- The server uses **Go**.
- The build produces **one binary**.
- The binary provides commands: `serve`, `import`, `migrate`, `backup`, and `export`.

`serve` starts the HTTP server. The server binds to `127.0.0.1:8080` by default. The user can set a local network address in configuration.

The app also provides `account add`, `account list`, and `import list` helper commands.

### 4.2 HTTP

- The server uses **`chi`** for HTTP routing.
- The server exposes a versioned JSON API at `/api/v1`.
- The server also serves the web user interface and HTMX endpoints.

The JSON API is the contract for clients. A future desktop client must use this API. The contract is in `docs/api.md`.

The server also serves the web user interface and HTMX endpoints. The HTML routes are private to the web client. They are not a contract.

### 4.2.1 Configuration

The server reads two environment variables:

| Variable | Default | Use |
| --- | --- | --- |
| `BUDGET_DATA_DIR` | `./data` | Database, raw imports, and backups. |
| `BUDGET_ADDR` | `127.0.0.1:8080` | Listen address for `serve`. |

Command flags override the environment variables.

### 4.2.2 Browser mutation guard

NFR-1 has no authentication. A hostile web page can send a request to localhost. For every mutation, the server checks the `Origin` header when the header is present. The origin host must match the request host. A mismatch returns HTTP 403. A request with no `Origin` is allowed, because command-line clients send no `Origin`.

### 4.3 Database

- The database is **one SQLite file**.
- The server enables **WAL mode**.
- The server stores money as **integer minor units** (NFR-5).
- The server uses one database connection and a busy timeout of 5 seconds.
- The server applies schema changes with SQL migration files in `db/migrations/`. The files are embedded in the binary.

### 4.4 Data directory

The server stores mutable data in one configurable data directory. The directory contains:

- `budget.db`
- `imports/`, which holds copied raw CSV files
- `backups/`, which holds database backups

The server never writes to the network.

### 4.5 Backup

The `backup` command uses `VACUUM INTO` to write one consistent SQLite file. The command can run while `serve` runs. The default output is `data/backups/budget-<timestamp>.db`.

## 5. Web client

### 5.1 Approach

- The web client uses **server-rendered HTML** and **HTMX**.
- The server renders pages with **Go `html/template`**.
- HTMX requests update parts of a page for actions such as filter, label, edit, and delete.

### 5.2 Styling

The project uses **Tailwind CSS**.

CSS defines visual design. HTMX defines interaction.

The build generates CSS from templates and source style files. The repository commits the generated CSS. A user does not need Node.js to run the app.

The server serves HTMX and the CSS from its own origin. The templates use no CDN. This rule supports NFR-4.

Build flow:

1. Keep source styles in `web/styles/input.css`.
2. Scan `web/templates/**/*.html` for Tailwind classes.
3. Generate `web/static/app.css`.
4. Embed `web/templates` and `web/static` in the Go binary.

### 5.3 Web routes

The web client provides these pages:

- Transactions: filters, paging, totals, label change, exclude, edit, create, and delete.
- Labels: create, rename, and delete.
- Accounts: create and list.
- Monthly report: net spend per label.
- Imports: list of imported files.

## 6. Import and workers

- Version 0.1 provides a command-line import command.
- The user supplies the CSV file path, the account, the bank profile, and optional period arguments.
- Each bank format uses one import profile. The profile parses rows and normalizes values.
- The import process hashes raw file bytes before parse (IMP-2).
- The import process checks for duplicate file hashes before it writes data (IMP-2).
- The import process writes each import in one database transaction (IMP-4).
- The import process parses every row before it writes data.
- The import process copies each imported raw CSV file into the managed data directory and records import metadata (IMP-5).
- The import process removes the copied file if the database transaction fails.
- A file hash has one global namespace. A unique index on `imports.sha256` enforces the rule.

Future automatic download jobs can live in worker code and reuse the same import profiles and import logic.

## 7. Repository layout

```text
cmd/budget/          Command-line entry point
internal/config/     Configuration loading
internal/db/         SQLite access, migrations runner, and queries
internal/domain/     Business rules and models
internal/importer/   CSV profiles and import logic
internal/api/        JSON API handlers
internal/web/        Web routes, HTMX handlers, and template helpers
db/migrations/       SQL migration files and embedded migration package
docs/                API contract and review notes
web/templates/       HTML templates
web/styles/          Tailwind source files
web/static/          Generated CSS and local HTMX file
```

The project may adjust package names when code exists. The project must keep clear boundaries between database access, domain rules, import logic, API, and web UI.

## 8. Data model

The initial model follows `requirements.md`:

- `accounts(id, name, type, currency, created_at)`
- `imports(id, account_id, file_name, stored_path, sha256, period_start, period_end, row_count, imported_at)`
- `transactions(id, account_id, external_id, posted_on, transacted_on, amount_minor, currency, payee, memo, label_id, excluded, deleted_at, source_import_id, created_at, updated_at)`
- `labels(id, name, created_at)`

Schema rules:

- `accounts.name` is unique and case-insensitive.
- `accounts.type` is one of `chequing`, `savings`, or `credit_card`.
- `imports.sha256` is unique.
- `labels.name` is unique and case-insensitive.
- `transactions.label_id` uses `ON DELETE SET NULL`.
- Account foreign keys use `RESTRICT`.
- The app puts no unique index on the transactions table in version 0.1.

## 9. Requirement decisions

This architecture records these decisions:

- **Delete model:** Use tombstone delete. Set `transactions.deleted_at` when the user deletes a transaction. Hide deleted rows from normal views.
- **Account creation:** Manual. The user creates an account before import.
- **Statement period:** The import command accepts optional `--period-start` and `--period-end` arguments.

These decisions support the behavior described in `requirements.md`.

## 10. Dependencies

Selected dependencies:

- **Router:** `github.com/go-chi/chi`
- **SQLite driver:** `modernc.org/sqlite` (pure Go)

The project must limit dependencies to those that provide clear value.

## 11. Future distribution

To support future self-hosted distribution:

- Keep the server as one Go binary.
- Embed web assets for release builds.
- Keep configuration in environment variables or one configuration file.
- Keep all mutable data in the data directory.
- Keep the JSON API stable and versioned for web and desktop clients.

## 12. Testing

The project has these test layers:

- **Unit tests** for domain rules and the Amex parser. Use table tests.
- **Database tests** against a temporary SQLite file. Apply the real migrations.
- **API tests** with `httptest`. Cover each route and each error class.
- **Import tests** with a fixture of the Amex sample. Cover quoted newlines, signs, references, duplicate hashes, and a failed row.
- **Web tests** for status codes and key HTML. HTMX partials return the partial, not the full page.
- **Benchmark** for NFR-3. Build 10,000 rows, then measure the list handler.

Run `go test ./...` before each merge. Run `go vet ./...` before each merge.

## 13. Consequence for requirements

Earlier drafts stated NFR-2 as Python. The project uses Go. `requirements.md` v0.2 states Go.

