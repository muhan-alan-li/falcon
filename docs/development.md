# Development

## Toolchain

- Go 1.24 or later.
- Node.js 22 or later for the client build.
- SQLite is not needed. The app uses the pure Go driver.

## Commands

```sh
npm ci
npm run typecheck
npm test
npm run build

make build
go test ./...
go vet ./...
make bench
```

`make build` builds the client, then the Go binary. The Go binary embeds
`web/dist`. Git does not track `web/dist`. Run `make web-install` once and
`make web-build` before the first Go build.

## Client work

Run the Go server and the Vite server in two terminals:

```sh
make dev-api
npm run dev
```

Open `http://127.0.0.1:5173`. Vite proxies `/api` to `http://127.0.0.1:8080`.

```text
web/src/api/         Typed API client and types
web/src/components/  Shared components
web/src/hooks/       Data and layout hooks
web/src/lib/         Money, date, and filter helpers
web/src/pages/       One file for each page
web/src/index.css    Tailwind entry and design tokens
```

Add a route in `web/src/App.tsx` and a page in `web/src/pages/`. After a client
change, run `npm run build` and restart the server.

## Local run

```sh
make account        # First account.
make import         # OWNER, FILE, ACCOUNT, PERIOD_START, and PERIOD_END.
make serve          # Foreground server. Stop the service first.
make export OUT=transactions.csv
make backup BACKUP_OUT=backup.db
```

The account name can repeat for different users. Set `OWNER=Alex` or `OWNER=Sam`
when the name is not unique.

## Seed data

1. Copy `db/seeds/local.example.sql` to `db/seeds/local.sql`.
2. Fill in the real names and emails.
3. Run `make seed`.

Git ignores `db/seeds/local.sql`. Never commit the file. A fresh database can
skip the seed. The server then creates the user on the first visit.

## Service

`make deploy`, `make start`, `make status`, and `make stop` manage the systemd
user service. The default data directory is `./data`. The default address is
`127.0.0.1:8080`. `DATA_DIR` and `ADDR` override these values.

The service runs `scripts/run-budget.sh`. The script binds localhost and the
Tailscale IPv4 address on port 8080. Public access uses Cloudflare Tunnel. See
`docs/deployment.md`.

For local work without an Access token, run `budget serve --dev-trust-local`.
The server uses `--dev-user` or `BUDGET_DEV_USER`.

## Tests

Run `npm run typecheck`, `npm test`, `go test ./...`, and `go vet ./...` before
a merge. Run `make bench` for the performance result.

The Go tests cover the domain, CSV parser, database, API, Plaid client, cipher,
service, and worker. The client tests cover money parsing, filters, the
dashboard, review, labels and budgets, transactions, imports, and the user
switcher.

## Plaid

Version 0.2 adds `internal/plaid`, `internal/plaid/sync`, migrations `0005`,
`0006`, and `0007`, and the `react-plaid-link` package. The commands above still apply. Plaid is off by
default. The configuration is in `docs/deployment.md`.

## Git workflow

- Keep `main` green.
- Do feature work on a branch.
- Write commit messages in the imperative.
