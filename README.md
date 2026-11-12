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
deploy/              systemd user unit
scripts/             Service start helper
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
make install-service  # Build, install, enable, and start the user service.
make status
make stop
```

The service starts at boot. It listens on `127.0.0.1:8080` and on the Tailscale address on the same port. `make status` prints both addresses.

Open `/dashboard` for the latest completed statement period. Use `/budgets` to set a monthly amount for each label.

To run in the foreground, use `make run`. Stop the service first.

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

Run `make help` to list all targets. Override `DATA_DIR` and `ADDR` when necessary:

```sh
make install-service DATA_DIR=./data ADDR=127.0.0.1:8090
```

Without Make, use the binary:

```sh
./budget migrate
./budget account add --name Amex --type credit_card --currency CAD
./budget import --file activity.csv --account Amex --profile amex_ca
./budget serve
```

## Status

Version 0.1 is complete. It imports Amex Canada CSV files, stores transactions, supports labels and review, and serves the web client.

The dashboard shows the latest completed statement period. It includes cash flow, expenses by label, budget status, top merchants, and recent transactions. See `requirements.md` for the scope.
