# QA report

Date: 2026-11-17. Scope: web client and API, version 0.1 with users and spaces.
Full detail is in the git history.

## Results

- `npm run typecheck`, `npm test`, `go test ./...`, `go vet ./...`, and
  `npm run build` pass.
- Client tests: 49 pass in 9 files.
- Go tests cover the space boundary: per-space unique names, a foreign-space
  404, shared-space isolation, and `auth/me`.
- The migration ran on a copy of the live database. The row counts did not
  change: 2 accounts, 4 labels, 4 budgets, 64 transactions, and 2 imports.
  `PRAGMA foreign_key_check` returned no row.
- NFR-3: the 100-row query from 10,000 rows runs in 7.43 ms. The limit is one
  second.
- NFR-4: the built client loads no remote resource. Fonts and assets are local
  files.
- `npm audit`: 0 vulnerabilities.

The browser smoke test was not re-run for this change. Run the commands above
after a change. The performance result comes from `make bench`.
