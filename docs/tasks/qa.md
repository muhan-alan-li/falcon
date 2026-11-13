# Task: verification and acceptance

## Goal

Verify the merged app against `requirements.md`. Add a smoke test, a performance benchmark, a Makefile, and a QA report.

## Read first

- `AGENTS.md`
- `requirements.md`
- `architecture.md`
- `docs/api.md`
- `docs/tasks/` all briefs

## Ownership

You own these files:

- `internal/integration/`
- `scripts/`
- `Makefile`
- `docs/qa-report.md`

Do not edit product code in `internal/` or `cmd/` unless you find a blocking bug. Report a blocking bug in the report. You may add test files under `internal/integration/`.

Do not edit `go.mod` or `go.sum` unless a new test dependency is necessary. Prefer the standard library.

## Work

1. Run `npm run typecheck`, `npm test`, `go test ./...`, `go vet ./...`, and `go build ./...`.
2. Build the binary. Use a temporary data directory.
3. Run these steps:
   - `migrate`
   - `account add`
   - `import` with `internal/importer/testdata/amex_sample.csv`
   - `import` the same file again and confirm the refusal
   - `import list`
   - `export`
   - `backup`
4. Start `serve` on `127.0.0.1` with a free port. Use a short shell wait. When it is up, test:
   - `/api/v1/health`
   - accounts, labels, transactions, dashboard, budgets, imports
   - create a label, set it on a transaction, then clear it
   - exclude a transaction and check the total
   - export CSV
   - the client pages `/dashboard`, `/transactions`, `/setup`, `/imports`
   - the old routes `/labels`, `/budgets`, `/accounts`, and `/reports` redirect
   - the client assets under `/assets/`
   - a client route returns `index.html`
   - a missing asset returns 404
   - a cross-origin mutation returns 403
5. Check NFR-4. Search `web/dist/index.html` and the client assets for `http://` and `https://` that load a resource. Report any CDN use.
6. Add an automated integration test in `internal/integration/`. Cover import, duplicate refusal, API list, label set and clear, and client delivery. Use `httptest`.
7. Add a benchmark for NFR-3 in `internal/integration/`. Seed 10,000 transactions. Measure one HTTP request for 100 rows through the API handler. Report `ns/op`.
8. Add a `Makefile` with `build`, `web-build`, `web-test`, `test`, and `vet` targets.
9. Write `docs/qa-report.md`. Record each command, the result, and any gap. State the NFR-3 number.

## Acceptance

```sh
npm run typecheck
npm test
go test ./...
go vet ./...
go build ./...
```

Report the test output and the NFR-3 number. Do not commit.
