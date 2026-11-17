# Budget

A budgeting app for one household. The app imports bank CSV files, stores transactions in SQLite, and serves a web client. All data stays on the machine. Each person has a personal space. The household has one shared space.

## Parts

| Part | Role |
| --- | --- |
| Server | Owns the SQLite database, applies rules, and serves the JSON API and web client. |
| Web client | React and TypeScript application. Reads and writes through the JSON API. |
| Import command | Reads one CSV file, checks its hash, and writes one statement. |

The server owns the data. A client never opens the SQLite file.

## Requirements and design

- `requirements.md` records the product requirements.
- `architecture.md` records the architecture decisions.
- `docs/api.md` records the JSON API contract.
- `docs/deployment.md` records the Cloudflare Tunnel setup.
- `docs/design-family-access.md` records the users and spaces design.
- `docs/qa-report.md` records the acceptance results.

## Repository layout

```text
cmd/budget/          Command-line entry point
internal/            Server code
db/migrations/       SQL migrations
web/src/             React and TypeScript sources
web/dist/            Built client (not tracked)
web/assets.go        Embed of the built client
deploy/              systemd user unit
scripts/             Service start helper
docs/                API contract, deployment, and design notes
```

## Build

The Go build needs Go 1.24 or later. The client build needs Node.js 22 or later.

```sh
npm ci          # First time only. Installs the client build tools.
make build      # Builds the client, then the Go binary.
```

`go build -o budget ./cmd/budget` also works. Run `make web-build` first when `web/dist` is empty.

## Test

```sh
npm run typecheck
npm test
go test ./...
go vet ./...
make bench
```

`make test` runs the client tests and the Go tests.

The full test suite and the performance result are in `docs/qa-report.md`.

## Development

Run the Go server and the Vite development server in two terminals:

```sh
make dev-api
npm run dev
```

Open `http://127.0.0.1:5173`. Vite proxies `/api` to `http://127.0.0.1:8080`.

The Go server serves the client build in `web/dist` at `http://127.0.0.1:8080`. Run `make build` after a client change.

## Use

On this machine, use the Makefile:

```sh
make seed                 # First time only. Applies the local seed file.
make account SPACE=Alex   # First time only. Creates the default Amex account.
make import FILE=activity.csv ACCOUNT=Amex SPACE=Alex
make deploy                # Build, install, enable, and restart the hosted client.
make status
make stop
```

The service starts at boot. It listens on `127.0.0.1:8080` and on the Tailscale address on the same port. `make status` prints both addresses.

Open `/s/<space_id>/dashboard` for the latest month with included transactions.
The old paths send you to the first space of your user.
Use `/s/<space_id>/setup` to manage accounts, labels, and monthly budgets.
The header has a space switcher. It keeps the current page.
The dashboard shows one calendar month, cash flow, net spend by label, budget status, and top merchants.
The dashboard can filter by account.

To run in the foreground, use `make serve`. Stop the service first.

## Tailnet access

Open `http://<host>.<tailnet>.ts.net:8080` or `http://100.x.y.z:8080` from a tailnet device. The MagicDNS name needs MagicDNS on the client. If the name does not resolve, use the Tailscale IP.

The app has no login. Tailscale controls access. Restrict access with Tailscale ACLs.

### Optional HTTPS with Tailscale Serve

Tailscale Serve needs the operator role. Run this one-time command:

```sh
sudo tailscale set --operator=$USER
```

Port 443 on this machine is used by Pi-hole. Use a free port for Budget:

```sh
sudo tailscale serve --bg --https=8444 http://127.0.0.1:8080
tailscale serve status
```

Open `https://<host>.<tailnet>.ts.net:8444`. Do not use port 443 for Budget on this machine.

Run `make help` to list all targets. Use `make serve ADDR=127.0.0.1:8090` for a custom foreground address. The hosted service uses port 8080.

Without Make, use the binary:

```sh
./budget migrate
./budget seed --file db/seeds/local.sql
./budget space list
./budget account add --space Alex --name Amex --type credit_card --currency CAD --format amex_ca
./budget import --space Alex --file activity.csv --account Amex
./budget serve
```

A verified Cloudflare Access email maps to a user. A request with no token
uses the development user. Set the email in `BUDGET_DEV_USER` in `.env`.

## Spaces

The database has two users and three spaces:

| User | Emails | Spaces |
| --- | --- | --- |
| Alex | `alex.other@example.com`, `alex.work@example.com` | Alex, Shared |
| Sam | `sam@example.com` | Sam, Shared |

The local seed file `db/seeds/local.sql` creates these users. Git does not
track the file. Copy `db/seeds/local.example.sql` and fill in the real names
and emails. A user with a new email gets a personal space on the first visit.

## Status

Version 0.1 is complete. It imports Amex Canada CSV files, stores transactions, supports labels and review, and serves the React web client. It has two users and separate personal spaces.

The dashboard shows one calendar month in one framed panel. It includes cash flow, net spend by label, budget status, and top merchants. See `requirements.md` for the scope.
