# Design: users and spaces

Status: implemented in migration `0004_spaces`. Deployment is in `docs/deployment.md`.

## What is live

- The server verifies a Cloudflare Access token on every request. The package is `internal/access`.
- Flags: `--cf-team`, `--cf-aud`, `--dev-trust-local`, and `--dev-user`.
- Every verified email maps to a user. The database has one or more emails for each user.
- Each user has a personal space. All users are members of one shared space.
- Accounts, labels, and budgets belong to one space. A transaction inherits the space of its account.
- The client has a space switcher in the header. The active space is in the URL path: `/s/<space_id>/...`.

## Deployment identity

A local seed file creates two users and one shared space:

| User | Emails | Spaces |
| --- | --- | --- |
| Alex | `alex.other@example.com`, `alex.work@example.com` | Alex, Shared |
| Sam | `sam@example.com` | Sam, Shared |

The real names and emails live in `db/seeds/local.sql`. Git does not track
that file. To add a user later, edit the seed file, or sign in with the new
email. A new email gets a personal space on the first visit.

A verified email that the database does not know creates a user on the first
visit. That user gets a personal space and membership in the shared space.

## Goals

- Each member has a personal space for private accounts and labels. The family
  has one shared space.
- Budgets belong to a space. A family budget never mixes with a personal budget.
- The existing data moves with no loss. It moved to the personal space of Alex.

## Non-goals

- No per-transaction split of shared expenses. A member adds a transaction to a
  shared account. Every member sees the whole transaction.
- No per-member permissions. A member sees a whole space or no part of it.
- A personal account cannot use a label from the shared space.

## Schema

```sql
CREATE TABLE users (id, name, created_at);
CREATE TABLE user_emails (email PRIMARY KEY, user_id, created_at);
CREATE TABLE spaces (id, kind CHECK (kind IN ('personal', 'shared')), name UNIQUE, created_at);
CREATE TABLE space_members (space_id, user_id, PRIMARY KEY (space_id, user_id));
ALTER TABLE accounts ... -- rebuilt with space_id and UNIQUE (space_id, name)
ALTER TABLE labels   ... -- rebuilt with space_id and UNIQUE (space_id, name)
```

Rules:

- `users.name` is not unique. `user_emails.email` is unique and case-insensitive.
- `spaces.name` is unique and case-insensitive.
- A transaction gets its space through its account. The `transactions` table has
  no `space_id` column.
- `budgets` follows the label, so a budget belongs to one space.
- SQLite cannot alter an old unique constraint, so migration `0004` rebuilds the
  `accounts` and `labels` tables.
- `Migrate` turns foreign key enforcement off for each migration and runs
  `PRAGMA foreign_key_check` before it commits.

## API and client

- Reads take `space_id` as a query parameter. A read without `space_id` uses the
  personal space of the caller.
- Mutations infer the space from the account or label. An account or label
  create request has `space_id`. A missing `space_id` uses the personal space.
- A request for a foreign space returns HTTP 404. The response does not reveal
  the space.
- `GET /api/v1/auth/me` returns `{user, spaces:[{id, kind, name}]}` from the
  token identity.
- The client keeps the active space in the URL path: `/s/<space_id>/dashboard`,
  `/s/<space_id>/transactions`, and so on. The old paths redirect to the first
  space of the user.
- The JSON contract stays v1. New fields are additive.

## Tests

- Database tests cover the migration, the per-space unique names, and a foreign
  space.
- API tests cover `auth/me`, a foreign space 404, and shared-space isolation.
- Client tests cover the space switcher and the path change.
