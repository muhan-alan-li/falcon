# API v1

Status: contract for version 0.1.

The server serves JSON at `/api/v1`. JSON field names use snake_case.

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

- Mutations must use `Content-Type: application/json`, or `application/x-www-form-urlencoded` for HTML forms.
- If a mutation has an `Origin` header, the host must match the request host. Otherwise the server returns HTTP 403.

## Accounts

### GET /api/v1/accounts

```json
{"accounts":[{"id":1,"name":"Amex","type":"credit_card","currency":"CAD","created_at":"2026-11-12T20:00:00Z"}]}
```

### POST /api/v1/accounts

Request:

```json
{"name":"Amex","type":"credit_card","currency":"CAD"}
```

`type` is one of `chequing`, `savings`, `credit_card`. `currency` is three uppercase letters.

Response: HTTP 201 with the account object.

## Labels

### GET /api/v1/labels

```json
{"labels":[{"id":1,"name":"Food","created_at":"2026-11-12T20:00:00Z","transaction_count":12}]}
```

`transaction_count` counts rows that are not deleted.

### POST /api/v1/labels

Request: `{"name":"Food"}`. Response: HTTP 201 with the label object.

### PATCH /api/v1/labels/{id}

Request: `{"name":"Groceries"}`. Response: HTTP 200 with the label object.

### DELETE /api/v1/labels/{id}

The server sets `label_id` to NULL on the affected transactions. The transactions stay. Response: HTTP 204.

## Transactions

### GET /api/v1/transactions

Query parameters:

| Name | Type | Rule |
| --- | --- | --- |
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

The request holds any subset of the writable fields: `posted_on`, `transacted_on`, `amount_minor`, `payee`, `memo`, `label_id`, `excluded`. Response: HTTP 200 with the transaction object.

### DELETE /api/v1/transactions/{id}

The server sets `deleted_at`. Response: HTTP 204.

### POST /api/v1/transactions/bulk-delete

Request: `{"ids":[1,2,3]}`. Response: `{"deleted":3}`.

### GET /api/v1/transactions/export.csv

The route accepts the same filters as the list route. It returns `text/csv`. The default omits tombstones. `include_deleted=1` includes them.

## Reports

### GET /api/v1/reports/spend-by-label?month=2026-10&account_id=1

`month` is required and uses `YYYY-MM`.

```json
{
  "month":"2026-10",
  "rows":[{"label_id":null,"label_name":"Unlabeled","spend_minor":12345,"transaction_count":7}],
  "total_spend_minor":12345
}
```

The rule:

- Select rows in the month by `posted_on`, with `deleted_at IS NULL` and `excluded = 0`.
- Sum `-amount_minor` for each label. A refund offsets spend.
- Group rows with no label under `label_id: null`.

## Dashboard

### GET /api/v1/dashboard?period_start=2026-09-01&period_end=2026-10-31

Both period parameters are optional. Provide both or neither. If both are absent, the server uses the latest completed statement period. A completed period ends before today. If no period is complete, `period` is null.

```json
{
  "period":{"start":"2026-09-01","end":"2026-10-31"},
  "periods":[{"start":"2026-09-01","end":"2026-10-31"}],
  "months":2,
  "days":61,
  "money_in":98501,
  "money_out":119993,
  "net":-21492,
  "transaction_count":40,
  "expense_count":39,
  "average_daily":1967,
  "largest_expense":11088,
  "categories":[{
    "label_id":1,"label_name":"Food","spend_minor":34425,
    "transaction_count":14,"monthly_budget_minor":15000,
    "period_budget_minor":30000,"remaining_minor":-4425,
    "over_budget":true,"over_budget_by_minor":4425,"share_pct":29
  }],
  "merchants":[{"payee":"Store","spend_minor":11088,"transaction_count":1}],
  "recent":[],
  "total_budget_minor":60000,
  "budget_count":3,
  "budgeted_spend_minor":76090,
  "unbudgeted_spend_minor":43903,
  "budget_pct":100,
  "over_budget_count":2,
  "over_budget_minor":17795
}
```

Rules:

- `money_in` sums positive amounts. `money_out` sums negative amounts as a positive value. `net` is the sum of all amounts.
- Categories use charges only: negative amounts that are not deleted and not excluded.
- `share_pct` is the category share of total charges.
- `period_budget_minor` is the monthly budget times `months`.
- `recent` holds up to five transactions.
- `periods` lists the completed statement periods, newest first.

## Budgets

### GET /api/v1/budgets

```json
{"budgets":[{"label_id":1,"label_name":"Food","amount_minor":15000,"updated_at":"2026-11-12T20:00:00Z"}]}
```

### PUT /api/v1/budgets/{label_id}

Request: `{"amount_minor":15000}`. The amount is zero or more. Response: HTTP 200 with the budget.

A null or absent amount clears the budget and returns HTTP 204.

### DELETE /api/v1/budgets/{label_id}

Clears the budget. Response: HTTP 204.

## Imports

### GET /api/v1/imports

```json
{"imports":[{"id":1,"account_id":1,"file_name":"activity.csv","stored_path":"imports/abc-activity.csv","sha256":"abc...","period_start":null,"period_end":null,"row_count":40,"imported_at":"2026-11-12T20:00:00Z"}]}
```

## Health

### GET /api/v1/health

Response: `{"status":"ok"}`.
