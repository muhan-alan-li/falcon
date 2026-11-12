# Development

## Toolchain

- Go 1.24 or later.
- Node.js 20 or later, only to regenerate CSS.
- SQLite is not needed. The app uses the pure Go driver.

## Commands

```sh
go build ./...
go test ./...
go vet ./...

# Apply migrations to the default data directory.
go run ./cmd/budget migrate

# Run the server.
go run ./cmd/budget serve
```

## CSS

The repository commits `web/static/app.css`. The server embeds this file.

To change styles, edit `web/styles/input.css` or the templates, then run:

```sh
npm install
npm run css
```

## Test data

`activity.csv` is a sample Amex file. The file is personal data and is not committed in a real repository. Tests use a fixture under `internal/importer/testdata/`.

## Git workflow

- Keep `main` green.
- Do feature work on a branch.
- Run `go test ./...` and `go vet ./...` before a merge.
- Write commit messages in the imperative.
