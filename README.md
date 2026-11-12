# Budget

A personal budgeting app for one user. The app imports bank CSV files, stores transactions in SQLite, and serves a web client. All data stays on the machine.

## Parts

| Part | Role |
| --- | --- |
| Server | Owns the SQLite database, applies rules, and serves the JSON API and web client. |
| Web client | Runs in a browser. Reads and writes through the server. |
| Import command | Reads one CSV file, checks its hash, and writes one statement. |

The server owns the data. A client never opens the SQLite file.

## Requirements and design

- `requirements.md` records the product requirements.
- `architecture.md` records the architecture decisions.
- `docs/api.md` records the JSON API contract.
- `docs/review.md` records the review findings.
- `docs/qa-report.md` records the acceptance results.

## Repository layout

```text
cmd/budget/          Command-line entry point
internal/            Server code
db/migrations/       SQL migrations
web/                 Templates, styles, and static files
docs/                API contract and review notes
```

## Build

```sh
make build
# or
go build -o budget ./cmd/budget
```

## Test

```sh
make test
make vet
make bench
```

The full test suite and the performance result are in `docs/qa-report.md`.

## Use

On this machine, use the Makefile:

```sh
make account          # First time only. Creates the default Amex account.
make import FILE=activity.csv ACCOUNT=Amex
make start            # Starts the server in the background.
make status
make stop
```

To run in the foreground, use `make run`.

Open `http://127.0.0.1:8080`.

## Tailnet access

Use the `make tailnet` target. The target binds the server to the Tailscale address.

```sh
make tailnet
make status
```

The command prints the Tailscale address. Use the Tailscale IP or the MagicDNS name from a tailnet device:

```text
http://100.x.y.z:8080
http://<host>.<tailnet>.ts.net:8080
```

The app has no login. Tailscale controls access to the app. Restrict access with Tailscale ACLs.

### Optional HTTPS with Tailscale Serve

Tailscale Serve needs the operator role. Run this one-time command:

```sh
sudo tailscale set --operator=$USER
```

Then serve the local port with HTTPS:

```sh
make stop
make start
tailscale serve --bg --https=443 http://127.0.0.1:8080
```

Open `https://<host>.<tailnet>.ts.net`.

Use either `make tailnet` or Tailscale Serve. Do not use both at the same time. Tailscale Serve expects the app on `127.0.0.1`.

Run `make help` to list all targets. Override `DATA_DIR` and `ADDR` when necessary:

```sh
make start DATA_DIR=./data ADDR=127.0.0.1:8090
```

Without Make, use the binary:

```sh
./budget migrate
./budget account add --name Amex --type credit_card --currency CAD
./budget import --file activity.csv --account Amex --profile amex_ca
./budget serve
```

## Status

Version 0.1 is complete. It imports Amex Canada CSV files, stores transactions, supports labels and review, and serves the web client. See `requirements.md` for the scope.
