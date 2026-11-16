# Design: family spaces

Status: the network path and token verification are implemented. This doc holds the remaining design: users, spaces, and the data migration. Deployment is in `docs/deployment.md`.

## What is already live

- The server verifies a Cloudflare Access token on every HTTP request. The package is `internal/access`.
- Flags: `--cf-team`, `--cf-aud`, and the development-only `--dev-trust-local`.
- Every family member signs in with Google. The allow-list has three emails.

## Remaining goals

- Each member has a personal space for private accounts and labels. The family has one shared space.
- Budgets belong to a space. A family budget never mixes with a personal budget.
- The existing data migrates with no loss.

## Non-goals

- No per-transaction split of shared expenses. Any member adds a transaction to a shared account and every member sees the whole transaction.
- No per-member permissions. Any member who can sign in sees the family space.

## Schema

Migration `0004_family_access`:

```sql
CREATE TABLE spaces (
    id         INTEGER PRIMARY KEY,
    kind       TEXT NOT NULL CHECK (kind IN ('personal', 'family')),
    name       TEXT NOT NULL COLLATE NOCASE UNIQUE,
    created_at TEXT NOT NULL
);

CREATE TABLE space_members (
    space_id INTEGER NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    user_id  INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (space_id, user_id)
);

ALTER TABLE accounts ADD COLUMN space_id INTEGER NOT NULL REFERENCES spaces(id);
ALTER TABLE labels  ADD COLUMN space_id INTEGER NOT NULL REFERENCES spaces(id);
CREATE UNIQUE INDEX idx_accounts_space_name ON accounts(space_id, name COLLATE NOCASE);
CREATE UNIQUE INDEX idx_labels_space_name  ON labels(space_id, name COLLATE NOCASE);
```

Rules:

- Every verified token email maps to a `users` row. A new email creates the row on first visit, with no admin flag.
- Each user gets one personal space at creation. There is one family space, and every user is a member.
- A transaction inherits its space through its account. The `transactions` table gets no `space_id`.
- `budgets` follows the label, so a budget belongs to one space already.
- SQLite cannot alter an old unique constraint, so the migration rebuilds the `accounts` and `labels` tables.
- The migration moves all existing accounts and labels into the family space, because the current data is the shared family data.

## API and client changes

- Reads take `space_id` as a query parameter. Mutations infer the space from the account or label, and the server checks membership.
- A request for a foreign space returns HTTP 404, not HTTP 403. The response does not reveal the space.
- `GET /api/v1/auth/me` returns `{user, spaces:[{id, kind, name}]}` from the token identity.
- The client stores the active space in the URL query and adds a space switcher in the header.
- The JSON contract stays v1. New fields are additive.

## Testing

- Unit tests: email mapping, space membership, foreign-space 404.
- The integration test fixture grows two users and two spaces.
