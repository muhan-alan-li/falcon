# Task: command-line interface

## Goal

Implement the command-line interface in `cmd/budget/`.

## Read first

- `AGENTS.md`
- `requirements.md`
- `architecture.md`
- `docs/api.md`
- `internal/config/config.go`
- `internal/db/` all files
- `internal/importer/importer.go`
- `cmd/budget/main.go`

## Rules

- Do not edit any file outside `cmd/budget/`.
- Do not edit `go.mod` or `go.sum`.
- Use the `flag` package.
- Global flag `--data-dir` comes before the command. It overrides `BUDGET_DATA_DIR`.
- `serve` and `migrate` keep their current behavior.
- Return errors to `main`. Do not call `os.Exit` in a command function.
- Write clear errors to standard error. Exit status 1 on error.
- The app must not call the network.

## Commands

### account add

Flags: `--name`, `--type`, `--currency`. Create one account. Print the account ID and name.

### account list

Print a table with ID, name, type, and currency. Print a message when the list is empty.

### import

Flags: `--file`, `--account`, `--profile` (default `amex_ca`), `--period-start`, `--period-end`.

Call `importer.Run`. Print the import ID, row count, and first 12 characters of the hash. On a duplicate hash error, print the error. On a bad row, print the error.

### import list

Print a table with ID, file name, account, period, row count, and imported date. Get the account name with `GetAccount`.

### backup

Flag `--out`. The default output is `data/backups/budget-<UTC timestamp>.db`. Call `Store.Backup`. Print the output path.

### export

Flags: `--out` (default `-` for standard output), `--include-deleted`.

Write CSV with this header:

```text
id,account,currency,posted_on,transacted_on,amount,amount_minor,payee,memo,label,excluded,source_file,created_at,updated_at
```

Use `domain.FormatMinor` for `amount`. Use `ListTransactions` with `Limit: 0`.

### version

Print the version.

## Tests

Add `cmd/budget/main_test.go`. Test these cases with a temporary data directory:

1. `migrate` creates the database.
2. `account add` then `account list` shows the name.
3. A duplicate account returns an error.
4. `backup` writes a file.
5. `export` writes the header and a transaction row.
6. An unknown command returns an error.

Call `run(args)` directly. Do not run the real server in a test.

## Acceptance

```sh
go test ./cmd/budget/...
go vet ./cmd/budget/...
go build ./...
```

Report the test output. Do not commit.
