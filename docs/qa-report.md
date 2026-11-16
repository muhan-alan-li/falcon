# QA report

Date: 2026-11-12. Scope: web client and API, version 0.1. Full detail is in the git history.

## Results

- `npm run typecheck`, `npm test`, `go test ./...`, `go vet ./...`, and `npm run build` pass.
- Client tests: 35 pass in 7 files.
- Browser smoke test: 51 of 51 checks pass, no console errors.
- NFR-3: the 100-row query from 10,000 rows runs in 3.43 ms. The limit is one second.
- NFR-4: the built client loads no remote resource. Fonts and assets are local files.
- `npm audit`: 0 vulnerabilities.

Re-run the commands above after a change. The performance result comes from `make bench`.
