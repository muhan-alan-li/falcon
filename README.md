# Budget

A budgeting app for one household. It links supported banks with Plaid and
keeps CSV import as a fallback. It stores transactions in SQLite and serves a
React web client. Plaid is optional. Each user has a separate set of accounts,
labels, and budgets. Any signed-in user can view the data of every user. A
user can change only their own data.

## Parts

| Part | Role |
| --- | --- |
| Server | Owns the SQLite database, applies rules, and serves the JSON API and web client. |
| Web client | React and TypeScript application. Reads and writes through the JSON API. |
| Import command | Reads one CSV file, checks its hash, and writes one statement. |

The server owns the data. A client never opens the SQLite file.

## Documentation

- `requirements.md` records the product requirements.
- `architecture.md` records the architecture.
- `docs/api.md` records the JSON API contract.
- `docs/deployment.md` records access and deployment.
- `docs/development.md` records local setup and test commands.

## Use

Open `/u/<user_id>/dashboard` for the latest month. The dashboard shows cash
flow, net spend by label, budget status, top merchants, and an account filter.
The header has a user switcher. All users can view the data of every user.

Open `/u/<user_id>/review` to label unreviewed transactions and set monthly
budgets. Swipe a card up or press **Mark reviewed** to finish it.
Open `/u/<user_id>/transactions` to search transactions and edit own rows.
Open `/u/<user_id>/connections` to link and manage own Plaid bank connections.

The old paths send the user to the current user. Cloudflare Access guards the
public URL. Tailscale controls access on the tailnet.

## Users

The database has two users:

| User | Emails |
| --- | --- |
| Alex | `alex.other@example.com`, `alex.work@example.com` |
| Sam | `sam@example.com` |

The local seed file `db/seeds/local.sql` creates these users. Git does not track
the file. Copy `db/seeds/local.example.sql` and fill in the real names and
emails. A user with a new email gets a user record on the first visit. There is
no shared space.

## Status

Version 0.2 is implemented. The app links RBC, Amex Canada, and Wealthsimple
Cash with Plaid. It puts each new transaction in a review carousel. The user
sets labels and monthly budgets on the review page. The app also has a
dashboard, two users, and per-user data. Plaid is disabled by default.
