# API v1

Status: implemented in version 0.2. The server serves JSON at `/api/v1`.
Field names use snake_case.

## Rules

- Dates use `YYYY-MM-DD`.
- Timestamps use RFC 3339 in UTC.
- Money is a signed integer in minor units. Money out is negative.
- A read takes an optional `user_id`. A read without it uses the caller.
- Any signed-in user can view the data of any user.
- A write for another user returns HTTP 403. A user can change only own data.
- A mutation with an `Origin` header must have a same-origin host. Otherwise the server returns HTTP 403.
- JSON mutations use `Content-Type: application/json`.
- A CSV upload uses `multipart/form-data` and has a 64 MiB limit.
- The error body has this shape:

```json
{"error":{"code":"duplicate_hash","message":"..."}}
```

## Routes

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/v1/health` | Return `{"status":"ok"}`. |
| `GET` | `/api/v1/auth/me` | Return the user and all users that the user can view. |
| `GET` | `/api/v1/accounts` | List the accounts of a user. |
| `POST` | `/api/v1/accounts` | Create an account by hand. |
| `GET` | `/api/v1/formats` | List the CSV statement formats. |
| `GET` | `/api/v1/labels` | List the labels of a user. |
| `POST` | `/api/v1/labels` | Create a label. |
| `PATCH` | `/api/v1/labels/{id}` | Rename a label. |
| `DELETE` | `/api/v1/labels/{id}` | Delete a label. Transactions keep a null label. |
| `GET` | `/api/v1/transactions` | List transactions with filters and paging. |
| `POST` | `/api/v1/transactions` | Create a transaction. |
| `GET` | `/api/v1/transactions/export.csv` | Export the filtered rows as CSV. |
| `POST` | `/api/v1/transactions/bulk-delete` | Delete a set of transactions. |
| `GET` | `/api/v1/transactions/{id}` | Read one transaction. |
| `PATCH` | `/api/v1/transactions/{id}` | Change writable transaction fields. |
| `DELETE` | `/api/v1/transactions/{id}` | Delete one transaction. |
| `GET` | `/api/v1/dashboard` | Return the month summary. |
| `GET` | `/api/v1/dashboard/months` | List the months with included rows. |
| `GET` | `/api/v1/budgets` | List the budgets of a user. |
| `PUT` | `/api/v1/budgets/{label_id}` | Set a monthly budget. |
| `DELETE` | `/api/v1/budgets/{label_id}` | Clear a monthly budget. |
| `GET` | `/api/v1/imports` | List the CSV imports of a user. |
| `POST` | `/api/v1/imports` | Upload one CSV statement. |
| `POST` | `/api/v1/plaid/link-token` | Create a Link token for a new Item. |
| `POST` | `/api/v1/plaid/exchange` | Exchange a public token and store the Item. |
| `GET` | `/api/v1/plaid/items` | List the Items and accounts of a user. |
| `POST` | `/api/v1/plaid/items/{id}/accounts` | Map selected Plaid accounts and start a sync. |
| `POST` | `/api/v1/plaid/items/{id}/update-link` | Create an update-mode Link token. |
| `POST` | `/api/v1/plaid/items/{id}/update-complete` | Mark a repaired Item active and queue a sync. |
| `POST` | `/api/v1/plaid/transactions/{id}/resolve` | Set the CAD amount for a foreign-currency row. |
| `DELETE` | `/api/v1/plaid/items/{id}` | Remove the Item at Plaid and wipe the local token. |
| `POST` | `/api/v1/plaid/webhook` | Receive a Plaid webhook. |

The webhook route does not use the user session. It requires a valid Plaid JWT
and body hash. Every other route requires the user session.

## Transaction query

| Name | Type | Rule |
| --- | --- | --- |
| `user_id` | integer | Optional. Default is the caller. Any user is readable. |
| `account_id` | integer | Optional. |
| `label_id` | integer | Optional. |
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
rows. A `needs_review` row does not enter a total. `includes_pending` shows
whether pending rows are in the total.

`GET /api/v1/dashboard/months` returns `{"months":["YYYY-MM", ...]}`. The list
is newest first. It accepts `user_id` and `account_id`.

## Plaid fields

- An account has `plaid_linked`.
- A transaction has `source`, `pending`, `reviewed`, `needs_review`, `review_reason`, `original_amount_minor`, `original_currency`, and `fx_rate`.
- A new transaction has `reviewed = false`. A PATCH with `reviewed` sets the review state.
- A PATCH on a Plaid row cannot change `account_id`. The server returns HTTP 409.
- A PATCH or delete on a Plaid row records the user edit or tombstone.
- A CSV import into a Plaid-linked account returns HTTP 409 with `plaid_account_linked`.
- `POST /api/v1/plaid/link-token` returns HTTP 409 with `plaid_item_limit` when the user has `BUDGET_PLAID_MAX_ITEMS` non-revoked Items. The default is 2.
- A read of `/api/v1/transactions/{id}` works for any signed-in user. A PATCH or DELETE needs the owner.

## Error codes

| Status | Code | Cause |
| --- | --- | --- |
| 400 | `validation_error` | A field is missing or invalid. |
| 400 | `import_failed` | A CSV row failed validation. |
| 401 | `unauthorized` | The user session is absent or invalid. |
| 403 | `forbidden` | The origin does not match the host, or the write targets another user. |
| 404 | `not_found` | The object does not exist for the user. |
| 409 | `duplicate_hash` | The app imported this CSV file before. |
| 409 | `plaid_account_exists` | The Plaid account is already mapped. |
| 409 | `plaid_account_linked` | The app account already has a Plaid mapping. |
| 409 | `plaid_item_limit` | The user has the maximum non-revoked Items. |
| 409 | `plaid_item_login_required` | The bank login needs a repair. |
| 409 | `plaid_review_required` | The row needs a CAD amount. |
| 409 | `plaid_update_failed` | The Item does not need a reconnect. |
| 400 | `plaid_currency_unsupported` | The account currency is not CAD. |
| 400 | `plaid_account_type_unsupported` | The account type has no app type. |
| 400 | `plaid_investment_unsupported` | The account is an investment account. |
| 400 | `plaid_invalid_link_token` | The Link token is absent or expired. |
| 401 | `plaid_webhook_invalid` | The webhook signature or body hash is wrong. |
| 409 | `plaid_name_taken` | The account name is used by the user. |
| 413 | `file_too_large` | The CSV file is over 64 MiB. |
| 502 | `plaid_exchange_failed` | Plaid rejected the public token. |
| 502 | `plaid_remove_failed` | Plaid did not remove the Item. |
| 503 | `plaid_disabled` | The feature flag is off. |
| 503 | `plaid_not_configured` | A required setting or key is absent. |
