# API v1

Status: contract for version 0.1.

The server serves JSON at `/api/v1`. JSON field names use snake_case. The React web client uses this contract.

## Conventions

- Dates are `YYYY-MM-DD`.
- Timestamps are RFC 3339 in UTC.
- Money is a signed integer in minor units. Money out is negative.
- An unknown route returns HTTP 404.
- A bad request returns HTTP 400.
- A missing object returns HTTP 404.
- A conflict returns HTTP 409.
- The error body has this shape:

```json
{"error":{"code":"duplicate_hash","message":"..."}}
```

- A space holds accounts, labels, and budgets. A caller sees only the spaces
  that the caller is a member of.
- Reads take an optional `space_id` query parameter. A read without `space_id`
  uses the personal space of the caller.
- A request for a space that the caller is not a member of returns HTTP 404.
- Mutations must use `Content-Type: application/json`, `application/x-www-form-urlencoded` for HTML forms, or `multipart/form-data` for the file upload.
- If a mutation has an `Origin` header, the host must match the request host. Otherwise the server returns HTTP 403.
- An uploaded statement file holds at most 64 MiB. A larger upload returns HTTP 413.

## Session

### GET /api/v1/auth/me

The server reads the identity from the Cloudflare Access token. It returns the
user and the spaces of the user.

```json
{
  "user": {"id":1,"name":"Alex","email":"alex.work@example.com"},
  "spaces": [
    {"id":1,"kind":"personal","name":"Alex"},
    {"id":3,"kind":"shared","name":"Shared"}
  ]
}
```

A personal space comes first. A user with no valid token returns HTTP 401.

## Accounts

### GET /api/v1/accounts

`space_id` selects one space. The response holds the accounts of that space.

```json
{"accounts":[{"id":1,"space_id":1,"name":"Amex","type":"credit_card","currency":"CAD","format":"amex_ca","created_at":"2026-11-12T20:00:00Z"}]}
```

### POST /api/v1/accounts

Request:

```json
{"space_id":1,"name":"Amex","type":"credit_card","currency":"CAD","format":"amex_ca"}
```

`space_id` is optional. A missing value uses the personal space of the caller.
`type` is one of `chequing`, `savings`, `credit_card`. `currency` is three uppercase letters. `format` is one of the statement format ids from `GET /api/v1/formats`.

Response: HTTP 201 with the account object.

## Formats

### GET /api/v1/formats

The statement formats. One format maps to one bank CSV layout. The account stores its format. The import uses the account format to pick the parser.

```json
{"formats":[{"id":"amex_ca","label":"Amex Canada"},{"id":"wealthsimple_ca","label":"Wealthsimple Canada"}]}
```

## Labels

### GET /api/v1/labels

`space_id` selects one space.

```json
{"labels":[{"id":1,"space_id":1,"name":"Food","created_at":"2026-11-12T20:00:00Z","transaction_count":12}]}
```

`transaction_count` counts rows that are not deleted.

### POST /api/v1/labels

Request: `{"space_id":1,"name":"Food"}`. `space_id` is optional. A missing value
uses the personal space of the caller. Response: HTTP 201 with the label object.

### PATCH /api/v1/labels/{id}

Request: `{"name":"Groceries"}`. Response: HTTP 200 with the label object.

### DELETE /api/v1/labels/{id}

The server sets `label_id` to NULL on the affected transactions. The transactions stay. Response: HTTP 204.

## Transactions

### GET /api/v1/transactions

Query parameters:

| Name | Type | Rule |
| --- | --- | --- |
| `space_id` | integer | Optional. Default is the personal space. |
| `account_id` | integer | Optional. |
| `label_id` | integer | Optional. |
| `unlabeled` | `1` | Optional. Selects rows with no label. |
| `from` | date | Optional. Inclusive. |
| `to` | date | Optional. Inclusive. |
| `q` | text | Optional. Matches payee or memo, case-insensitive. |
| `excluded` | `true` or `false` | Optional. Selects one value. |
| `include_deleted` | `1` | Optional. Includes tombstones. |
| `limit` | integer | Default 100. Maximum 500. Use `0` for all rows. |
| `offset` | integer | Default 0. |
| `sort` | text | `date_desc` (default), `date_asc`, `amount_desc`, `amount_asc`. |

Response:

```json
{
  "transactions":[{
    "id":1,"account_id":1,"account_name":"Amex","external_id":"AT26...",
    "posted_on":"2026-10-28","transacted_on":"2026-10-28",
    "amount_minor":-1000,"currency":"CAD","payee":"EXAMPLE COFFEE SHOP",
    "memo":"","label_id":2,"label_name":"Transit","excluded":false,
    "deleted_at":null,"source_import_id":1,"source_file_name":"activity.csv",
    "created_at":"2026-11-12T20:00:00Z","updated_at":"2026-11-12T20:00:00Z"
  }],
  "total_count":40,
  "included_count":39,
  "total_minor":-21492,
  "limit":100,
  "offset":0
}
```

`total_count` counts all rows that match the filter, including excluded rows. `included_count` and `total_minor` omit excluded rows. `total_minor` is the sum of `amount_minor`.

### POST /api/v1/transactions

Request:

```json
{
  "account_id":1,"posted_on":"2026-10-28","transacted_on":"2026-10-28",
  "amount_minor":-1000,"payee":"Store","memo":"","label_id":null,"excluded":false
}
```

The server reads `currency` from the account. If the request has a different currency, the server returns HTTP 400. Response: HTTP 201 with the transaction object.

### GET /api/v1/transactions/{id}

Response: the transaction object.

### PATCH /api/v1/transactions/{id}

The request holds any subset of the writable fields: `account_id`, `posted_on`, `transacted_on`, `amount_minor`, `payee`, `memo`, `label_id`, `excluded`. Response: HTTP 200 with the transaction object.

When `account_id` changes, the server sets `currency` from the new account.

### DELETE /api/v1/transactions/{id}

The server sets `deleted_at`. Response: HTTP 204.

### POST /api/v1/transactions/bulk-delete

Request: `{"ids":[1,2,3]}`. Response: `{"deleted":3}`.

### GET /api/v1/transactions/export.csv

The route accepts the same filters as the list route. It returns `text/csv`. The default omits tombstones. `include_deleted=1` includes them.

## Dashboard

### GET /api/v1/dashboard?month=2026-10&account_id=1

- `space_id` selects one space. The default is the personal space.
- `month` is optional. If it is empty, the server uses the latest month with included transactions. If there are no included transactions, the server uses the current month.
- `account_id` is optional. If it is empty, the server uses all accounts of the space. An account of another space returns HTTP 404.
- An invalid month returns HTTP 400.
- An invalid or non-positive account id returns HTTP 400.

Response:

```json
{
  "month": "2026-10",
  "days": 31,
  "money_in": 98501,
  "money_out": 119993,
  "net": -21492,
  "transaction_count": 40,
  "expense_count": 39,
  "average_daily": 1967,
  "largest_expense": 11088,
  "categories": [{
    "label_id": 1,
    "label_name": "Food",
    "spend_minor": 34425,
    "transaction_count": 14,
    "monthly_budget_minor": 15000,
    "remaining_minor": -19425,
    "over_budget": true,
    "over_budget_by_minor": 19425,
    "share_pct": 29
  }],
  "merchants": [{"payee": "Store", "spend_minor": 11088, "transaction_count": 1}],
  "recent": [],
  "total_budget_minor": 15000,
  "budget_count": 1,
  "budgeted_spend_minor": 34425,
  "unbudgeted_spend_minor": 0,
  "budget_pct": 100,
  "over_budget_count": 1,
  "over_budget_minor": 19425
}
```

Rules:

- A month uses the range `[first day, first day of next month)`.
- Transactions belong to a month by `posted_on`.
- A statement period that spans two months is split by the posted date of each transaction.
- `money_in` sums positive amounts. `money_out` sums negative amounts as a positive value. `net` is the sum of all amounts.
- `spend_minor` is the net spend for the label. It includes refunds. A positive refund lowers the label spend.
- Categories include negative amounts and positive refunds that are not deleted and not excluded.
- `share_pct` is the category share of total net category spend. If total net category spend is zero or negative, `share_pct` is 0. If a category net spend is negative, `share_pct` is 0.
- Budgets are monthly. The server uses `monthly_budget_minor` for the selected month.
- Budget comparison uses net spend.
- `remaining_minor = monthly_budget_minor - spend_minor`.
- `over_budget = spend_minor > monthly_budget_minor`.
- `recent` holds up to five transactions.

## Budgets

### GET /api/v1/budgets

`space_id` selects one space.

```json
{"budgets":[{"label_id":1,"label_name":"Food","amount_minor":15000,"updated_at":"2026-11-12T20:00:00Z"}]}
```

### PUT /api/v1/budgets/{label_id}

Request: `{"amount_minor":15000}`. The amount is zero or more. Response: HTTP 200 with the budget.

A null or absent amount clears the budget and returns HTTP 204.

### DELETE /api/v1/budgets/{label_id}

Clears the budget. Response: HTTP 204.

## Imports

### POST /api/v1/imports

The request uses `multipart/form-data` with these fields:

| Field | Type | Rule |
| --- | --- | --- |
| `file` | file | One CSV file. At most 64 MiB. Required. |
| `account_id` | integer | The target account. Required. |
| `period_start` | date | Required. |
| `period_end` | date | Required. Not before `period_start`. |

The server loads the account, reads the account `format`, and parses the file with that format parser. The server checks the SHA-256 hash before the parse. The write is all or nothing.

Response: HTTP 201 with the import object and the row count:

```json
{"import":{"id":2,"account_id":1,"file_name":"activity.csv","stored_path":"imports/abc-activity.csv","sha256":"abc...","period_start":"2026-10-01","period_end":"2026-10-31","row_count":40,"imported_at":"2026-11-12T20:00:00Z"},"row_count":40}
```

Errors:

| Status | Code | Cause |
| --- | --- | --- |
| 400 | `validation_error` | A field is missing or invalid. |
| 400 | `import_failed` | The parse failed or a row failed validation. The message names the file, the line, and the reason. |
| 409 | `duplicate_hash` | The server recorded this file hash before. The message names the file, the account, the first 12 hash characters, and the first import date. |
| 413 | `file_too_large` | The file is over 64 MiB. |

### GET /api/v1/imports

`space_id` selects one space. The response holds the imports of the accounts of
that space.

```json
{"imports":[{"id":1,"account_id":1,"file_name":"activity.csv","stored_path":"imports/abc-activity.csv","sha256":"abc...","format":"amex_ca","period_start":null,"period_end":null,"row_count":40,"imported_at":"2026-11-12T20:00:00Z"}]}
```

## Health

### GET /api/v1/health

Response: `{"status":"ok"}`.
