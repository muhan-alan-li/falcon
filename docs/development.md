# Development

## Toolchain

- Go 1.24 or later.
- Node.js 20 or later, only to regenerate CSS.
- SQLite is not needed. The app uses the pure Go driver.

## Commands

```sh
make build
make test
make vet
make bench

make migrate
go run ./cmd/budget serve
```

## Local run

Use the Makefile targets:

```sh
make account        # First account. Uses the ACCOUNT, TYPE, and CURRENCY defaults.
make import         # FILE, ACCOUNT, PROFILE, PERIOD_START, and PERIOD_END.
make run            # Foreground server. Stop the service first.
make install-service  # Build, install, enable, and start the user service.
make start
make status
make logs
make stop
```

The default data directory is `./data`. The default address is `127.0.0.1:8080`. The variables `DATA_DIR` and `ADDR` override these values.

```sh
make start DATA_DIR=./data ADDR=127.0.0.1:8090
```

Other data commands:

```sh
make import-list
make export OUT=transactions.csv
make backup BACKUP_OUT=backup.db
```

## Tailnet access

The user service runs `scripts/run-budget.sh`. The script binds `127.0.0.1:8080` and the Tailscale IPv4 address on the same port.

```sh
make install-service
make status
make stop
```

The service is enabled and starts at boot. The user has lingering enabled.

For HTTPS through Tailscale Serve, set the operator role one time:

```sh
sudo tailscale set --operator=$USER
```

Port 443 on this machine is used by Pi-hole. Use a free port:

```sh
sudo tailscale serve --bg --https=8444 http://127.0.0.1:8080
tailscale serve status
```

Tailscale Serve proxies `127.0.0.1:8080`.

## CSS and theme

The repository commits `web/static/app.css`. The server embeds this file. Manrope is vendored in `web/static/fonts/`.

The colour family is a set of tokens at the top of `web/styles/input.css`. Change the tokens there. Do not change the component rules to change a colour.

To change styles, edit `web/styles/input.css` or the templates, then run:

```sh
make css-install
```

## Test data

`activity.csv` is a sample Amex file. The file is personal data and is not committed in a real repository. Tests use a fixture under `internal/importer/testdata/`.

## Git workflow

- Keep `main` green.
- Do feature work on a branch.
- Run `go test ./...` and `go vet ./...` before a merge.
- Write commit messages in the imperative.
