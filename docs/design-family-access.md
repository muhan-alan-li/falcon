# Design: Family access

Status: proposed. This doc extends `architecture.md` for multi-user access over Cloudflare Tunnel.

## Goals

- Family members open the app in a browser on a laptop or a phone. No VPN client and no install.
- The server stays on the home server. No router port forwarding.
- One gate only: Cloudflare Access with Google sign-in. The app has no passwords and no login page.
- Each member has a personal space for private accounts and labels. The family has one shared space for family accounts and labels.
- Budgets belong to a space. A family budget never mixes with a personal budget.
- The existing data migrates with no loss.

## Non-goals for this design

- No per-transaction split of shared expenses. Any member adds a transaction to a shared account and every member sees the whole transaction.
- No per-member permissions. Any member who can log in sees the family space.
- No app-level login. Identity comes from Cloudflare Access. If you later leave Cloudflare, you add app login at that point.

## Network path

```text
Browser ── HTTPS ──> Cloudflare (budget.example.com)
                     │  Access policy: Google sign-in + allow-list
                     │  tunnel, outbound from home
                     v
                 cloudflared (home server)
                     │  http, localhost only, with signed token
                     v
                 budget serve --addr 127.0.0.1:8080
```

Setup steps:

1. Install `cloudflared` on the home server.
2. Run `cloudflared tunnel create budget`.
3. Write a config file. It routes `budget.example.com` to `http://localhost:8080`.
4. Run `cloudflared tunnel route dns budget budget.example.com`.
5. Install a systemd service for `cloudflared`.
6. In the Cloudflare Zero Trust panel, connect Google as an identity provider and add an Access policy for `budget.example.com`. The policy allows the family Google email addresses.

Notes:

- The Go server binds localhost only. Only `cloudflared` reaches it.
- Cloudflare ends TLS. The browser speaks HTTPS to Cloudflare.
- The `SameOriginGuard` needs no change. The browser sends the public host in `Origin` and Cloudflare keeps that host in `Host`.
- If the app later logs client IPs, it must read the `CF-Connecting-IP` header. The TCP peer address is a Cloudflare address.
- A member on the home Wi-Fi can use the tunnel URL or the tailnet URL. Both work.

## Identity with Cloudflare Access

Cloudflare Access adds a signed token to every request that passes the policy:

- Header: `Cf-Access-Jwt-Assertion`. It is a JWT.
- Claims: the member email (`sub` or `email`) and the audience tag (`aud`).
- Signature: Cloudflare publishes its public keys at `https://<team>.cloudflareaccess.com/cdn-cgi/access/certs`.

Server rules:

- Every HTTP request needs a valid token. A request with no header or a bad token returns HTTP 401.
- The server fetches the Cloudflare public keys and caches them. It refreshes them on demand after a failed check.
- A request must carry a valid signature, a matching audience, and a fresh expiry.
- The server looks up the email in `users`. A known email maps to that user. A new email creates the user row on first visit, with no admin flag.
- The flag `--dev-trust-local` is the one exception. It treats a request with no token as the admin context. Use it only for local development with `npm run dev`. The public service file never sets it.
- The `budget` CLI commands talk to the database directly. They send no HTTP requests and need no token.

## Free-tier notes

- Cloudflare Tunnel is free.
- Cloudflare Access is part of the Zero Trust free plan. The plan covers up to 50 users.
- Normal app traffic fits the free tier. There is no fee for the tunnel or the tokens.

Schema addition in migration `0004_family_access`:

```sql
CREATE TABLE users (
    id         INTEGER PRIMARY KEY,
    email      TEXT NOT NULL UNIQUE COLLATE NOCASE,
    name       TEXT NOT NULL DEFAULT '',
    is_admin   INTEGER NOT NULL DEFAULT 0 CHECK (is_admin IN (0, 1)),
    created_at TEXT NOT NULL
);
```

Command-line management, in the style of `account add`:

- `budget user list` prints the users with their admin flags.
- `budget user set-admin EMAIL on|off` changes the admin flag.
- `budget user delete EMAIL` refuses if it would leave zero admins.

## Spaces

Schema addition in the same migration:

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

- Each user gets one personal space at creation. Its name is the user email prefix.
- There is one family space. Every user is a member.
- A transaction inherits its space through its account. The transaction table gets no `space_id`.
- A user sees only transactions on accounts in their personal space or the family space.
- A user can list, create, and label only in their personal space and the family space.
- `budgets` follows the label, so a budget belongs to one space already. No change to `budgets`.
- Unique names for accounts and labels move from global to per space. SQLite cannot alter an old unique constraint, so the migration rebuilds the `accounts` and `labels` tables with the new columns and indexes.

Migration of existing data:

1. Create the family space and the admin user from a prompt or `BUDGET_ADMIN_EMAIL`.
2. Move all existing accounts and labels into the family space. The current data is the shared family data.
3. The admin can later create a personal space for private accounts with `budget account add --space personal`.

## API changes

- Every request carries the active space. The client sends `space_id` as a query parameter on reads. Mutations infer the space from the account or label they touch, and the server checks membership.
- A request for a space the user cannot see returns HTTP 404, not HTTP 403. The response does not reveal the space.
- `GET /api/v1/auth/me` returns `{user, spaces:[{id, kind, name}]}`. It reads the identity from the token.
- `GET /api/v1/accounts`, `/labels`, `/transactions`, and the dashboard take `space_id`. Without it, the server uses the personal space of the user.
- `POST /api/v1/accounts` and `/labels` take `space_id` in the body. The server checks membership.
- `GET /api/v1/formats` holds no user data. It needs no identity check.
- The JSON contract version stays v1. New fields are additive. Old fields keep their meaning.

## Client changes

- No login page. A visit through the tunnel shows the Cloudflare Google sign-in before the first request reaches the app.
- Store the active space in the URL query, next to the month and account filters. A reload keeps the view.
- Add a space switcher in the header. It lists the spaces from `GET /api/v1/auth/me`.
- Show the user name and a logout action. The logout action opens the Cloudflare Access logout URL, `https://<team>.cloudflareaccess.com/cdn-cgi/access/logout`.
- On a 401 response, show a notice that asks the user to reload the page and sign in again.

## Dependency and testing notes

- New Go dependency: `github.com/golang-jwt/jwt/v5` for token checks. Cloudflare publishes no official Go library for this step.
- Unit tests: token signature and audience checks, key cache refresh, email mapping, 401 on a request with no token, `--dev-trust-local` behavior.
- API tests: 401 with a bad token, 404 for a foreign space, per-space list results.
- The existing integration test grows a fixture with two users and two spaces.
- The `SameOriginGuard` tests still pass unchanged.

## Rollout order

1. Phase 1: users, spaces, migration of existing data, space switcher. Deploy behind localhost or the tailnet with `--dev-trust-local` until Phase 2. Do not expose the app publicly in this phase.
2. Phase 2: token verification. Every HTTP request needs a valid token. Test with a forged token and a real token through a test hostname.
3. Phase 3: `cloudflared` service, the Access policy with Google, and the public hostname. Test from a phone on mobile data.
