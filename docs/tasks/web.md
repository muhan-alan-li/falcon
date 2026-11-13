# Task: React web client

Status: complete.

## Goal

Replace the server-rendered HTMX client with a TypeScript and React client. Keep the product behavior in `requirements.md` and the API contract in `docs/api.md`.

## Read first

- `AGENTS.md`
- `architecture.md`, sections `Web client`, `Build and assets`, and `Testing`
- `requirements.md`
- `docs/api.md`
- `web/src/`
- `internal/web/web.go`
- `web/assets.go`

## Rules

- Keep `func New() http.Handler` in `internal/web/`.
- Serve `index.html` for a client route. Serve HTTP 404 for a missing asset.
- Serve `/assets/*` with a long immutable cache. Serve `index.html` with `no-store`.
- Use `//go:embed` for the built client. Do not load an asset from a CDN.
- Use the typed client in `web/src/api/`. Do not call `fetch` from a page.
- Keep the transaction filters, the paging offset, the selection mode, the dashboard month, and the dashboard account in the URL.
- Use no new runtime dependency unless the architecture records it.
- Escape all user text. React does this by default.
- Keep the layout usable at 1280 pixels and at 375 pixels.
- Follow the prose style in `AGENTS.md`.

## Client routes

- `/dashboard`: monthly overview, month selector, account filter, net spend by label, budget status, and merchants.
- `/transactions`: filters, totals, paging, label changes, exclude, delete, and bulk delete.
- `/transactions/new` and `/transactions/:id/edit`.
- `/setup`: accounts, labels, and monthly budgets.
- `/imports`.

The old routes `/labels`, `/budgets`, `/accounts`, and `/reports` are not pages. The client redirects old routes to the current pages.

## API routes

The client uses these routes:

- `/api/v1/accounts`
- `/api/v1/labels`
- `/api/v1/transactions`
- `/api/v1/dashboard`
- `/api/v1/budgets`
- `/api/v1/imports`

## Design

- Use one layout with a top bar and a nav for Dashboard, Transactions, Setup, and Imports.
- Use the Tailwind classes and design tokens in `web/src/index.css`.
- Use a plain table for each list.
- Make the label select and the exclude control update one row.
- Show a clear empty state on each page.
- Show a notice for a failed request. Keep the form input.

## Tests

Add client tests with Vitest and Testing Library. Cover:

1. Money format and parse.
2. Filter parse, encode, and limit.
3. Month label.
4. Dashboard month render.
5. Transactions render from a mock API.
6. Setup budget save.

Update the Go tests. Cover:

1. A client route returns `index.html`.
2. A missing asset returns HTTP 404.
3. The client assets have a long cache.
4. An API path does not pass through the client handler.

## Acceptance

```sh
npm run typecheck
npm test
npm run build
go test ./...
go vet ./...
```

Report the test output. Do not commit.
