# Task: JSON API

## Goal

Implement the JSON API in `internal/api/`. The contract is `docs/api.md`.

## Read first

- `AGENTS.md`
- `docs/api.md`
- `internal/db/` all files
- `internal/domain/` all files
- `internal/api/api.go`

## Rules

- Keep `func New(st *db.Store) http.Handler`.
- Serve full paths that start with `/api/v1`.
- Do not edit any file outside `internal/api/`.
- Do not edit `go.mod` or `go.sum`.
- Use `chi`.
- Map errors: `domain.ErrNotFound` to 404, `domain.ErrConflict` to 409, `domain.ErrValidation` to 400. Other errors to 500.
- Use the error body shape from `docs/api.md`.
- Use snake_case JSON.
- Limit default is 100. Maximum is 500. `limit=0` means all rows.
- For PATCH, implement an optional type. A field that is absent keeps the old value. A field with `null` clears a nullable value. Use `ClearLabel` and `ClearTransactedOn` on `domain.TransactionPatch`.
- For a transaction create, read the currency from the account. Reject a different currency.
- For CSV export, write a header and one row per transaction. Use `domain.FormatMinor` for the amount.
- Return `Content-Type: application/json` on JSON routes.
- Keep handlers small. Put shared decode and error helpers in this package.

## Routes

Implement every route in `docs/api.md`:

- health
- accounts list, create
- labels list, create, rename, delete
- transactions list, get, create, patch, delete, bulk delete, export CSV
- report spend by label
- imports list

## Tests

Add `internal/api/api_test.go`. Use `httptest` and a temporary database with the real migrations. Cover:

1. Health returns 200.
2. Account create returns 201. A duplicate name returns 409.
3. Label create, rename, delete. Delete clears the label on a transaction.
4. Transaction create inherits currency. A wrong currency returns 400.
5. List filters by account, date range, text, label, and unlabeled.
6. Totals omit excluded rows.
7. PATCH sets a label, then clears it with `null`.
8. DELETE sets a tombstone and hides the row from the list.
9. Bulk delete returns the count.
10. Export CSV has a header and a formatted amount.
11. Spend report groups by label.
12. A bad JSON body returns 400.

## Acceptance

```sh
go test ./internal/api/...
go vet ./internal/api/...
```

Report the test output. Do not commit.
