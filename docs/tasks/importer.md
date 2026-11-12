# Task: Amex CSV parser

## Goal

Implement the `amex_ca` parser in `internal/importer/amex.go`.

## Read first

- `AGENTS.md`
- `requirements.md`, section `Amex Canada profile`
- `internal/importer/importer.go`
- `internal/domain/models.go`
- `internal/domain/money.go`
- `internal/importer/testdata/amex_sample.csv`

## Rules

- Keep the `Profile` interface and the `amexCA` type name.
- Do not edit any file outside `internal/importer/` except the test fixture.
- Do not edit `go.mod` or `go.sum`.
- Use `encoding/csv`.
- Remove the UTF-8 BOM.
- Find columns by the exact header names. Reject a missing required column.
- Allow quoted fields with newlines. This is required for the Amex city field.
- Parse `Date Processed` and `Date` with layout `02 Jan 2006`. Store `YYYY-MM-DD`.
- Set `PostedOn` from `Date Processed`.
- Set `TransactedOn` from `Date`.
- Set `Payee` from `Merchant`. Remove repeated spaces.
- Parse `Amount` with `domain.ParseMinor`. Negate the result. A charge is positive in the file and negative in the app.
- Set `ExternalID` from `Reference`. Remove the outer single quotes.
- Set `Memo` from `Additional Information`.
- On a row error, return an error that names the line and the reason.
- Do not map `Foreign Spend Amount`, `Commission`, or `Exchange Rate`.

## Tests

Add `internal/importer/amex_test.go`. Cover these cases:

1. The fixture returns 4 rows.
2. The first row has `PostedOn` 2026-10-28, `AmountMinor` -1000, and a reference with no quotes.
3. The payment row has positive `AmountMinor` 98501.
4. Payee `EXAMPLE COFFEE SHOP     BURNABY` becomes `EXAMPLE COFFEE SHOP BURNABY`.
5. A bad amount returns an error with a line number.
6. A missing required header returns an error.

## Acceptance

```sh
go test ./internal/importer/...
go vet ./internal/importer/...
```

Report the test output. Do not commit.
