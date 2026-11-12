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
make run            # Foreground server.
make start          # Background server with a pid file and a log file.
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

## CSS

The repository commits `web/static/app.css`. The server embeds this file.

To change styles, edit `web/styles/input.css` or the templates, then run:

```sh
npm install
npm run css
# or
make css-install
```

## Test data

`activity.csv` is a sample Amex file. The file is personal data and is not committed in a real repository. Tests use a fixture under `internal/importer/testdata/`.

## Git workflow

- Keep `main` green.
- Do feature work on a branch.
- Run `go test ./...` and `go vet ./...` before a merge.
- Write commit messages in the imperative.
