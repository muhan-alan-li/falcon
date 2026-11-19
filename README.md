# Budget

A budgeting app for one household. It links supported banks with Plaid and
keeps CSV import as a fallback. It stores transactions in SQLite and serves a
React web client. Plaid is optional.

## Parts

| Part | Role |
| --- | --- |
| Server | Owns the SQLite database, applies the rules, and serves the JSON API and the web client. |
| Web client | React and TypeScript. Reads and writes through the JSON API. |
| Import command | Reads one CSV file, checks the hash for the account, and writes one statement. |

The server owns the data. A client never opens the database file.

## Use

Open `/u/<user_id>/dashboard` for the latest month, `/review` to label rows and
set budgets, `/transactions` to search and edit, and `/connections` to manage
Plaid. The header has a user switcher. The old paths redirect to the current
user. One entry point: Cloudflare Access in front of a loopback listener.

## Access

Three checks must pass before a caller reaches the data. A failure returns no
data and writes nothing.

1. Cloudflare Access adds a signed token. A request without one gets HTTP 401.
2. The email must be in `BUDGET_ALLOWED_EMAILS`. Otherwise HTTP 403
   `not_allowed`.
3. The email must have a row in `user_emails`. Otherwise HTTP 403
   `not_provisioned`.

A request never creates a user. To add a person, add a block to
`db/seeds/local.sql`, apply it with `make seed`, then add the email to
`BUDGET_ALLOWED_EMAILS`. The server refuses to start with an empty list.

Reads are shared. Writes are private. The rules behind both are in
`docs/architecture.md`.

## Documentation

- `docs/architecture.md` records the runtime, the access rules, the data, and
  the behaviour.
- `docs/api.md` records the JSON API.
- `docs/deployment.md` records the tunnel, the env file, and the checks.
- `docs/development.md` records local setup, commands, and tests.
