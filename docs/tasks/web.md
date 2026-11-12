# Task: web client

## Goal

Implement the server-rendered web client with HTMX and Tailwind in `internal/web/` and `web/`.

## Read first

- `AGENTS.md`
- `architecture.md`, section `Web client`
- `requirements.md`
- `docs/api.md`
- `internal/db/` all files
- `internal/domain/` all files
- `internal/web/web.go`

## Rules

- Keep `func New(st *db.Store) http.Handler`.
- Serve all paths that are not `/api/v1`.
- Do not edit any file outside `internal/web/` and `web/`.
- Do not edit `go.mod` or `go.sum`.
- The server embeds templates and static files. Create `web/assets.go` with package `webassets` and `//go:embed`. Import this package from `internal/web`.
- Use `html/template`. Do not use `text/template`.
- Use the local `/static/htmx.min.js`. Do not use a CDN.
- Use Tailwind classes. Run `npm install` and `npm run css` to write `web/static/app.css`. Commit the generated CSS.
- Do not edit `web/static/htmx.min.js`.
- All money uses `domain.FormatMinor`. Parse form money with `domain.ParseMinor`.
- All forms use `application/x-www-form-urlencoded`.
- HTMX requests return a partial. A normal request returns the full page.
- Escape all user text. The template engine does this by default.
- No inline JavaScript.

## Pages and routes

- `GET /` redirects to `/transactions`.
- `GET /transactions`: filters (account, label, unlabeled, date range, text, excluded), total, 100 rows, paging.
- `GET /transactions/rows`: the table partial for HTMX filters.
- `GET /transactions/new`: create form.
- `POST /transactions`: create, then redirect or return the row list.
- `GET /transactions/{id}/edit`: edit form.
- `POST /transactions/{id}`: update.
- `POST /transactions/{id}/delete`: tombstone delete.
- `POST /transactions/bulk-delete`: delete selected rows.
- `POST /transactions/{id}/label`: set or clear a label. Return the row partial.
- `POST /transactions/{id}/exclude`: toggle the excluded flag. Return the row partial.
- `GET /labels`: list with counts and forms to create, rename, and delete.
- `POST /labels`, `POST /labels/{id}/rename`, `POST /labels/{id}/delete`.
- `GET /accounts`, `POST /accounts`.
- `GET /reports`: month selector and net spend per label.
- `GET /imports`: list of imports.
- `GET /static/*`: embedded files with a cache header.

## Design

- Keep one layout with a top bar and a nav for Transactions, Labels, Accounts, Reports, Imports.
- Use a plain table. Make the label select and the exclude control update one row with HTMX.
- Show a clear empty state.
- Make it usable at 1280 pixels and at 375 pixels.

## Tests

Add `internal/web/web_test.go`. Use `httptest` and a temporary database. Cover:

1. `/` redirects.
2. `/transactions` returns 200 and shows a transaction payee.
3. `/transactions/rows` returns a partial with no `<html>`.
4. Create a label by form and see it in `/labels`.
5. Create an account by form.
6. Set a label on a transaction and check the row partial.
7. Reports return 200 and show a label name.

## Acceptance

```sh
go test ./internal/web/...
go vet ./internal/web/...
go build ./...
```

Report the test output. Do not commit.
