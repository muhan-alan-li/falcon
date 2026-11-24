# API v1

The server serves JSON at `/api/v1`. Field names use snake_case. This doc
records the parts that the code does not say by itself.

- The router in `internal/api/api.go` lists every route.
- `writeError` and `writeErrorCode` in the same file map an error to a status
  and a code. `internal/plaid/errors.go` holds the Plaid codes.
- `web/src/api/` holds the typed client.

## Rules

- Dates use `YYYY-MM-DD`. Timestamps use RFC 3339 in UTC.
- Money is a signed integer in minor units. Money out is negative.
- `POST /api/v1/accounts` accepts an empty `format`. Such an account holds manual
  transactions and cannot import a statement.
- A mutation with an `Origin` header must have a same-origin host. Otherwise the
  server returns HTTP 403.
- JSON mutations use `Content-Type: application/json` and a body of at most
  1 MiB. A CSV upload is `multipart/form-data` and at most 64 MiB. A bulk delete
  accepts at most 1000 ids.
- The read scope and the write scope are in `docs/architecture.md`.
- The error body has this shape:

```json
{"error":{"code":"duplicate_hash","message":"..."}}
```

## Transaction query

| Name | Type | Rule |
| --- | --- | --- |
| `user_id` | integer | Optional. Default is the caller. Any user is readable. |
| `account_id` | integer | Optional. |
| `label_id` | integer | Optional. |
| `direction` | `in` / `out` | Optional. Select money in or money out rows. |
| `unlabeled` | `1` | Optional. Select rows with no label. |
| `from` / `to` | date | Optional. Inclusive. |
| `q` | text | Optional. Match payee or memo. |
| `excluded` | `true` / `false` | Optional. |
| `pending` | `all` / `posted` / `pending` | Optional. Default is `all`. |
| `needs_review` | `true` / `false` | Optional. |
| `reviewed` | `true` / `false` | Optional. |
| `include_deleted` | `1` | Optional. Include tombstones. |
| `limit` | integer | Default 100. Maximum 500. `0` returns all rows. |
| `offset` | integer | Default 0. |
| `sort` | text | `date_desc`, `date_asc`, `amount_desc`, or `amount_asc`. |

The list response has `transactions`, `total_count`, `included_count`,
`total_minor`, `limit`, and `offset`. `total_count` includes excluded rows.
`included_count` and `total_minor` omit them.

## Dashboard query

| Name | Rule |
| --- | --- |
| `user_id` | Optional. Default is the caller. Any user is readable. |
| `month` | Optional. Format `YYYY-MM`. Default is the latest month with included rows. |
| `account_id` | Optional. An account of another user returns HTTP 404. |

The response has money totals, counts, label budgets, top merchants, and recent
rows. `categories` holds money out by label. `income_categories` holds money in
by label. A `needs_review` row does not enter a total. `includes_pending` shows
whether pending rows are in the total.

`GET /api/v1/dashboard/months` returns `{"months":["YYYY-MM", ...]}`. The list
is newest first. It accepts `user_id` and `account_id`.

## Plaid fields

- An account has `plaid_linked`.
- A transaction has `source`, `pending`, `reviewed`, `needs_review`,
  `review_reason`, `original_amount_minor`, `original_currency`, and `fx_rate`.
- A new transaction has `reviewed = false`. A PATCH with `reviewed` sets the
  review state.
- A PATCH on a Plaid row cannot change `account_id`. The server returns HTTP 409.
- A PATCH or delete on a Plaid row records the user edit or tombstone.
- A CSV import into a Plaid-linked account returns HTTP 409 with
  `plaid_account_linked`.
- A read of `/api/v1/transactions/{id}` works for any signed-in user. A PATCH or
  DELETE needs the owner.
- The Plaid webhook does not use the user session. Every other route does.
