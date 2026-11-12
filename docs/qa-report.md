# QA report

Date: 2026-11-12
Scope: merged version 0.1 app.

## Summary

The acceptance commands pass. The smoke test passes. The automated integration test passes. No blocking bug was found.

**NFR-3 result: 3,534,222 ns per operation (3.53 ms) for 100 rows from a set of 10,000.** The limit is one second.

No commit was made.

## Environment

- Go: 1.27.4, linux/amd64.
- CPU: Intel Core i5-7200U at 2.50 GHz.
- SQLite driver: `modernc.org/sqlite`.
- Data directory: a temporary directory in `/tmp/opencode/qa-smoke`.

## Acceptance commands

### `go test ./...`

```text
ok  	github.com/muhan-alan-li/falcon/cmd/budget	0.097s
?   	github.com/muhan-alan-li/falcon/db/migrations	[no test files]
ok  	github.com/muhan-alan-li/falcon/internal/api	0.068s
?   	github.com/muhan-alan-li/falcon/internal/config	[no test files]
ok  	github.com/muhan-alan-li/falcon/internal/db	0.073s
ok  	github.com/muhan-alan-li/falcon/internal/domain	0.004s
?   	github.com/muhan-alan-li/falcon/internal/httpx	[no test files]
ok  	github.com/muhan-alan-li/falcon/internal/importer	0.006s
ok  	github.com/muhan-alan-li/falcon/internal/integration	0.076s
ok  	github.com/muhan-alan-li/falcon/internal/web	0.069s
?   	github.com/muhan-alan-li/falcon/web	[no test files]
```

Result: pass. Exit code 0.

### `go vet ./...`

Result: pass. No output. Exit code 0.

### `go build ./...`

Result: pass. No output. Exit code 0.

## Manual smoke test

Build command:

```sh
go build -o /tmp/opencode/qa-smoke/budget ./cmd/budget
```

Command sequence and results:

| Step | Command | Result |
| --- | --- | --- |
| Migrate | `budget --data-dir ... migrate` | Pass. The app applied the migrations. |
| Add account | `budget --data-dir ... account add --name Amex --type credit_card --currency CAD` | Pass. The app printed `account 1: Amex`. |
| Import | `budget --data-dir ... import --file internal/importer/testdata/amex_sample.csv --account Amex --profile amex_ca` | Pass. The app printed `import 1: 4 rows, hash e60b1b0b86d9`. |
| Import again | The same import command. | Pass. The app refused the file with exit code 1. The error named the file, the account, the first 12 hash characters, and the import date. |
| Import list | `budget --data-dir ... import list` | Pass. The table showed one import with 4 rows. |
| Export | `budget --data-dir ... export` | Pass. The output had the header and 4 rows. |
| Backup | `budget --data-dir ... backup` | Pass. The app wrote `data/backups/budget-20261112T220246Z.db`. |
| Serve | `budget --data-dir ... serve --addr 127.0.0.1:42447` | Pass. The health route returned `{"status":"ok"}`. |

## API and web checks

The server ran on `127.0.0.1:42447`.

| Check | Result |
| --- | --- |
| `/api/v1/health` | 200 |
| Accounts list | 200 |
| Labels list | 200 |
| Transactions list | 200 |
| Report for `2026-10` | 200 |
| Imports list | 200 |
| Create label `Food` | 201 |
| Set label on transaction 1 | 200. The response had `label_id: 1` and `label_name: "Food"`. |
| Clear label on transaction 1 | 200. The response had `label_id: null`. |
| Total before exclude | 92147 |
| Exclude transaction 1 | 200 |
| Total after exclude | 93147 |
| Export CSV | 200. The output had a header and one row per transaction. |
| `/transactions` | 200 |
| `/labels` | 200 |
| `/accounts` | 200 |
| `/reports` | 200 |
| `/imports` | 200 |
| `/static/htmx.min.js` | 200 |
| `/static/app.css` | 200 |
| Cross-origin mutation | 403 |

The total changed from 92147 to 93147 after the exclude. The excluded row left the total. This result matches RPT-2 and TXN-4.

The cross-origin test sent `Origin: http://evil.example` to `POST /api/v1/labels`. The server returned 403.

## NFR-4 check

Command:

```sh
grep -rnoE '(src|href)="https?://[^"]*"' web/templates web/static
```

Result: no match. No template or static file loads a remote resource.

A wider search found one URL:

```text
web/static/app.css:1:/*! tailwindcss v4.3.5 | MIT License | https://tailwindcss.com */
```

The URL is a license comment. The app does not load it. The app uses no CDN.

## Automated integration test

File: `internal/integration/integration_test.go`.

The test uses `httptest`, a temporary data directory, and the real migrations. The test mounts the API handler and the web handler behind the same-origin guard. The test covers:

- Import of the Amex fixture.
- Duplicate refusal with the short hash and the first import date.
- API transaction list with the total and the payee.
- Label set and clear through the API.
- Status and content type for the five web pages.
- Status for `htmx.min.js` and `app.css`.
- Cross-origin refusal with 403.

Command:

```sh
go test ./internal/integration/...
```

Result: `ok github.com/muhan-alan-li/falcon/internal/integration 0.037s`.

## NFR-3 benchmark

File: `internal/integration/benchmark_test.go`.

The benchmark seeds 10,000 transactions in one import. It sends one API request for 100 rows through the API handler. The measurement is the handler time.

Command:

```sh
go test ./internal/integration/ -run '^$' -bench BenchmarkListTransactions100 -benchtime=3s -count=1
```

Output:

```text
goos: linux
goarch: amd64
pkg: github.com/muhan-alan-li/falcon/internal/integration
cpu: Intel(R) Core(TM) i5-7200U CPU @ 2.50GHz
BenchmarkListTransactions100-4   	    1017	   3534222 ns/op	  218982 B/op	    3774 allocs/op
PASS
ok  	github.com/muhan-alan-li/falcon/internal/integration	5.025s
```

**NFR-3 number: 3,534,222 ns per operation (3.53 ms).** The result is below the one second limit.

## Makefile

File: `Makefile`. Targets:

- `build`: `go build -o budget ./cmd/budget`.
- `test`: `go test ./...`.
- `vet`: `go vet ./...`.
- `css`: `npm run css`.

`make build`, `make vet`, and `make test` pass.

## Gaps

- `make css` needs `node_modules`. The final tree adds a `make css-install` target. The target runs `npm install`, then `npm run css`. The generated `web/static/app.css` is present and current.
- The benchmark runs in process with `httptest`. It does not use a network socket. NFR-3 asks for handler time, so this method matches the requirement.
- The manual smoke test used one account and the 4-row sample file. The automated test uses the same fixture.
