# QA report

Date: 2026-11-12
Scope: React and TypeScript web client, monthly dashboard, Setup page, version 0.1.

## Summary

The acceptance commands pass. The client tests pass. The Go tests pass. The browser smoke test passes with 51 of 51 checks and no console error.

**NFR-3 result: 3,429,600 ns per operation (3.43 ms) for 100 rows from a set of 10,000.** The limit is one second.

NFR-4 passes. The built client loads no remote resource.

No commit was made.

## Environment

- Go: 1.27.4, linux/amd64.
- Node.js: 26.10.0.
- npm: 11.19.1.
- React: 19.3.1.
- Vite: 7.3.8.
- Vitest: 5.1.0.
- TypeScript: 5.9.3.
- Browser test: Playwright 1.65.0, Chromium headless.
- CPU: Intel Core i5-7200U at 2.50 GHz.
- Data directory: a temporary directory in `/tmp/budget-monthly-smoke`.

## Acceptance commands

### `npm run typecheck`

Result: pass. Exit code 0. No output.

### `npm test`

```text
RUN  v5.1.0 /home/muhan-li/budget/web

Test Files  7 passed (7)
     Tests  35 passed (35)
```

The 35 tests are:

- 5 money format and parse tests.
- 11 filter parse, encode, and limit tests.
- 4 month label and timestamp tests.
- 3 dashboard render tests.
- 1 transactions render test.
- 3 Setup budget save tests.
- 8 paginated table tests.

### `go test -count=1 ./...`

```text
ok  	github.com/muhan-alan-li/falcon/cmd/budget	0.084s
?   	github.com/muhan-alan-li/falcon/db/migrations	[no test files]
ok  	github.com/muhan-alan-li/falcon/internal/api	0.138s
?   	github.com/muhan-alan-li/falcon/internal/config	[no test files]
ok  	github.com/muhan-alan-li/falcon/internal/db	0.121s
ok  	github.com/muhan-alan-li/falcon/internal/domain	(cached)
?   	github.com/muhan-alan-li/falcon/internal/httpx	[no test files]
ok  	github.com/muhan-alan-li/falcon/internal/importer	(cached)
ok  	github.com/muhan-alan-li/falcon/internal/integration	0.033s
ok  	github.com/muhan-alan-li/falcon/internal/web	0.011s
?   	github.com/muhan-alan-li/falcon/web	[no test files]
```

Result: pass. Exit code 0.

### `go vet ./...`

Result: pass. No output. Exit code 0.

### `npm run build`

Result: pass. Exit code 0.

```text
dist/index.html                                 0.52 kB │ gzip:   0.31 kB
dist/assets/manrope-latin-ext-C-cYlMBm.woff2   15.16 kB
dist/assets/manrope-latin-B6Sd7_ZV.woff2        24.53 kB
dist/assets/index-CTy4k4zu.css                  27.86 kB │ gzip:   6.52 kB
dist/assets/index-CFG1ExhY.js                  304.22 kB │ gzip:  94.09 kB
```

### `npm audit`

Result: 0 vulnerabilities.

### `make bench`

```text
BenchmarkListTransactions100-4   909   3429600 ns/op   218505 B/op   3774 allocs/op
```

**NFR-3 number: 3,429,600 ns per operation (3.43 ms).** The result is below the one second limit.

## Browser smoke test

The smoke test used Playwright and a Chromium headless browser. The server ran on `127.0.0.1:18080` with a temporary data directory. The test imported the Amex fixture with 40 rows. It created three labels, set two budgets, and created a second account with one transaction.

| Area | Checks | Result |
| --- | --- | --- |
| Dashboard | Title, navigation, default month, month label, URL month, net spend by label, category, merchants, monthly budget, September split, account filter, hidden budget comparison | Pass |
| Transactions | Title, payee, label clear, label restore, exclude, include, select mode | Pass |
| Setup | Title, sections, accounts, budget value, budget save, label create, label delete | Pass |
| Imports | Title, file name, row count | Pass |
| Redirects | `/labels`, `/budgets`, and `/accounts` to `/setup`; `/reports` to `/dashboard` | Pass |
| New transaction | Form, HTTP 201, row on the list | Pass |
| Edit transaction | Form, amount change, account change | Pass |
| Delete transaction | Row removed | Pass |
| Mobile layout | Dashboard, Setup, and Transactions at 375 px, no horizontal overflow | Pass |
| Console | No console error and no page error | Pass |

Result: 51 of 51 checks pass.

## Client delivery checks

| Check | Result |
| --- | --- |
| A client route returns `index.html` | 200 with `text/html` |
| `index.html` cache header | `no-store` |
| A built asset under `/assets/` | 200 with `public, max-age=31536000, immutable` |
| A missing asset under `/assets/` | 404 |
| A POST to a client route | 404 |
| An API path through the client handler | 404 |
| A cross-origin mutation | 403 |

The Go web test and the integration test cover these rules.

## NFR-4 check

Commands:

```sh
grep -rnoE '(src|href)="https?://[^"]*"' web/dist/index.html web/dist/assets/*.css
grep -oE '(import\(|from)["'"'"']https?://[^"'"'"']*' web/dist/assets/*.js
```

Result: no match for a remote resource. The index refers to two local assets:

```text
src="/assets/index-CFG1ExhY.js"
href="/assets/index-CTy4k4zu.css"
```

The fonts are local files in `web/dist/assets/`. The app uses no CDN.

## Gaps

- The client bundle is 304.22 kB before gzip and 94.09 kB after gzip. This size is acceptable for self-hosted use.
- The browser smoke test is a manual test for this report. The smoke script is outside the repository.
- A future task can add a Playwright test target to the repository.
