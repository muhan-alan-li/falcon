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

`make build` runs the client build, then `go build`. The Go build embeds the client build in `web/dist`. Git does not track `web/dist`. Run `make web-install` once and `make web-build` before the first Go build.

## Client development

Run the Go server and the Vite development server in two terminals:

```sh
make dev-api
npm run dev
```

Open `http://127.0.0.1:5173`. Vite proxies `/api` to `http://127.0.0.1:8080`.

The client source is in `web/src/`:

```text
web/src/api/         Typed API client and API types
web/src/components/  Shared components
web/src/hooks/       Data and layout hooks
web/src/lib/         Money, date, and filter helpers
web/src/pages/       One file for each page
web/src/index.css    Tailwind entry and design tokens
```

The client uses React Router. The server sends `index.html` for a client route. Add a route in `web/src/App.tsx` and a page in `web/src/pages/`.

After a client change, run `npm run build`. The Go server embeds `web/dist`, so restart the server to see the new build at `http://127.0.0.1:8080`.

## Local run

Use the Makefile targets:

```sh
make account        # First account. Uses the SPACE, ACCOUNT, TYPE, FORMAT, and CURRENCY defaults.
make import         # SPACE, FILE, ACCOUNT, PERIOD_START, and PERIOD_END.
make serve          # Foreground server. Stop the service first.
make export OUT=transactions.csv
make backup BACKUP_OUT=backup.db
```

The account name can repeat in different spaces. Set `SPACE=Alex` or
`SPACE=Shared` when the name is not unique.

## Seed data

The migration creates the schema with no users and no spaces. A local seed
file adds the users, the emails, and the spaces of one deployment.

1. Copy `db/seeds/local.example.sql` to `db/seeds/local.sql`.
2. Fill in the real names and emails.
3. Run `make seed`.

Git ignores `db/seeds/local.sql`. Never commit the file. A fresh database can
also skip the seed. The server then creates the user and a personal space on
the first visit.

`make deploy`, `make start`, `make status`, and `make stop` manage the systemd user service. The default data directory is `./data`. The default address is `127.0.0.1:8080`. The variables `DATA_DIR` and `ADDR` override these values.

```sh
make serve DATA_DIR=./data ADDR=127.0.0.1:8090
```

## Service and public access

The user service runs `scripts/run-budget.sh`. The script binds `127.0.0.1:8080` and the Tailscale IPv4 address on the same port. The service is enabled and starts at boot. The user has lingering enabled.

Public access runs through Cloudflare Tunnel. The setup is in `docs/deployment.md`. Every request needs a Cloudflare Access token. For local development without one, run `budget serve --dev-trust-local`. The server then uses the user in `--dev-user` or `BUDGET_DEV_USER`. Set the email in `.env`.

## CSS and theme

The client imports `web/src/index.css`. Tailwind CSS 4 reads the classes in `web/src/`. The design tokens are at the top of the file. Change the tokens there. Do not change the component rules to change a colour.

Manrope is vendored in `web/src/assets/fonts/`. The Vite build writes the fonts to `web/dist/assets/`.

## Test data

`activity.csv` is a sample Amex file. The file is personal data and is not committed in a real repository. Tests use a fixture under `internal/importer/testdata/`.

## Git workflow

- Keep `main` green.
- Do feature work on a branch.
- Run `npm run typecheck`, `npm test`, `go test ./...`, and `go vet ./...` before a merge.
- Write commit messages in the imperative.
