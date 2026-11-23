# Development

## Toolchain

- Go 1.25 or later.
- Node.js 22 or later for the client build.
- SQLite is not needed. The app uses the pure Go driver.
- Formatters: `gofumpt`, `goimports`, and `golines` in `$(go env GOPATH)/bin`.
  Install them with `go install mvdan.cc/gofumpt@latest`,
  `go install golang.org/x/tools/cmd/goimports@latest`, and
  `go install github.com/segmentio/golines@latest`.

## Format

`make fmt` formats the Go code and the client. `make fmt-check` reports a file
that the formatters would change.

The Go pipeline runs `golines` at 100 columns, then `gofumpt`, then
`goimports`. A long string literal or a long function type can still pass 100
columns. The client uses Prettier with the default settings.

Do not hand-format a file. Run `make fmt` after an edit.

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

The account name can repeat for different users. Set `OWNER=<name>` when the
name is not unique.

## Seed data

1. Copy `db/seeds/local.example.sql` to `db/seeds/local.sql`.
2. Fill in the real names and emails.
3. Run `make seed`.

Git ignores `db/seeds/local.sql`. Never commit the file. Every email in the seed
must also be in `BUDGET_ALLOWED_EMAILS`.

## Merchant backfill

Plaid can return a generic payee for Wealthsimple Cash rows. The CSV export
keeps the real merchant name. To copy those names into the database:

```sh
python3 scripts/backfill_wealthsimple_payees.py --csv <file>
python3 scripts/backfill_wealthsimple_payees.py --csv <file> --apply
```

The first command is a dry run. The second command writes the changes. The
script matches rows by amount and date. It skips a row with a user-edited payee.
It marks an updated payee as edited, so a later Plaid sync keeps the name. Run
`make backup` before you pass `--apply`.

## RBC PDF statements

RBC has no public export API yet. Use `scripts/import_rbc_pdf.py` until RBC ships
one. The script needs `pdftotext` from poppler-utils and `budget` on `PATH`. It
uses the Python standard library only.

The Go importer reads CSV files. The script reads a statement PDF and writes a
CSV with the columns of the `amex_ca` profile. Set the target account format to
`amex_ca` before you import. The Go importer still hashes the file, stores the
raw CSV at mode `0600`, and writes the rows in one transaction. The format label
in the database says `amex_ca` for an RBC account. This is a known trade-off.

Create a new account with the format:

```sh
budget account add --name "Example Visa" --type credit_card \
    --currency CAD --format amex_ca --user <user>
```

Run the script without `--apply` first. It prints the row count, the net amount,
and the import command. Then run it with `--apply`:

```sh
python3 scripts/import_rbc_pdf.py --account "Example Visa" \
    "samples/visa.pdf"
python3 scripts/import_rbc_pdf.py --account "Example Visa" --apply \
    "samples/visa.pdf"
```

The script detects the statement type. It supports the Visa card statement and
the chequing statement. It reads the period from the header. It converts every
money row. It skips the balance and summary lines.

Pass `--from` and `--to` to import a posting-date range. Both flags use
`YYYY-MM-DD`. The script filters on `posted_on` and clips the import period to
the range. This example imports October 1 onward:

```sh
python3 scripts/import_rbc_pdf.py --account "Example Visa" \
    --from 2026-10-01 --to 2026-11-21 --apply <statement.pdf>
```

For a Visa row, the transaction date, the posting date, and the reference number
are kept. The reference becomes the external ID. An automatic payment row has
no reference number, so its external ID is empty. For a chequing row, both dates
are the statement date. Continuation lines inherit the date of their section. A
merchant line under a contactless purchase becomes the payee.

The payee drops the trailing city and region. The full description stays in the
memo. Re-import the same PDF into the same account and the Go importer reports a
duplicate hash.

Run the parser tests with:

```sh
python3 -m unittest discover -s scripts -p 'test_import_rbc_pdf.py'
```

## Local auth

The systemd unit never carries `--dev-trust-local`. For local work, run the
server by hand:

```sh
budget serve --dev-trust-local --dev-user <email>
```

The flag lets a request with no token pass. Two rules still apply. The email
must be in `BUDGET_ALLOWED_EMAILS`, and it must have a row in `user_emails`.
Without `--dev-user` or `BUDGET_DEV_USER`, a request gets HTTP 401.

## Service

`make deploy`, `make start`, `make status`, and `make stop` manage the systemd
user service. `DATA_DIR` and `ADDR` override the defaults. The unit runs
`scripts/run-budget.sh`. See `deployment.md` for the tunnel.

## Tests

Run `npm run typecheck`, `npm test`, `go test ./...`, and `go vet ./...` before
a merge. Run `make bench` for the performance result. Run `gofmt -l cmd
internal` and expect no output.

The Go tests cover the domain, CSV parser, database, API, access guard, Plaid
client, cipher, service, and worker. The client tests cover money parsing,
filters, the dashboard, review, labels and budgets, transactions, imports, and
the user switcher.
