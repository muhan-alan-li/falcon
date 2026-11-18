# Deployment

This doc describes the Cloudflare Tunnel setup. The app uses users and per-user data.
The API contract is in `docs/api.md`.

## How it works

```text
Browser ── HTTPS ──> Cloudflare (<HOST>)
                     │  Access policy: Google sign-in + allow-list
                     │  tunnel, outbound from home
                     v
                 cloudflared (home server)
                     │  http, localhost only, with signed token
                     v
                 budget serve --addr 127.0.0.1:8080
```

- No router port forwarding. `cloudflared` connects out to Cloudflare.
- Cloudflare checks the Google sign-in against the allow-list. Cloudflare
  adds a signed token to every request that passes.
- The Go server verifies the token. A request without a valid token returns
  HTTP 401. The Plaid webhook is the only exception. See the version 0.2
  section below.
- The `budget` CLI commands read the database directly. They need no token.

## Requirements

- A domain on Cloudflare.
- `cloudflared` on the home server. Install it from
  <https://developers.cloudflare.com/cloudflare/one/connections/connect-networks/downloads/>.
- The Zero Trust free plan. It covers up to 50 users.

## Steps

1. Log in and create the tunnel:

   ```sh
   cloudflared tunnel login
   cloudflared tunnel create budget
   ```

2. Copy `deploy/cloudflared/config.example.yml` to
   `~/.cloudflared/config.yml`. Replace `<TUNNEL-ID>` and the hostname.

3. Route the hostname through the tunnel:

   ```sh
   cloudflared tunnel route dns budget <HOST>
   ```

4. Install the units as user services:

   ```sh
   mkdir -p ~/.config/systemd/user
   cp deploy/budget.service deploy/budget-cloudflared.service ~/.config/systemd/user/
   systemctl --user daemon-reload
   systemctl --user enable --now budget-cloudflared
   ```

5. Create `~/budget/.env` with the Cloudflare Access values:

   ```text
   BUDGET_ACCESS_TEAM_DOMAIN=<TEAM>.cloudflareaccess.com
   BUDGET_ACCESS_AUDIENCE=<APPLICATION-AUD-TAG>
   ```

   The file is machine-specific and git does not track it. Uncomment
   `EnvironmentFile=%h/budget/.env` in `budget.service`. Skip this step
   until you have the audience tag from step 7.

6. Connect Google as the identity provider. Three parts:

   **Part A: find the team name.**

   1. Open the Cloudflare dashboard, then Zero Trust. If a setup screen
      appears, enter a team name and choose the free plan.
   2. Open Settings, then Team name and domain. Write down the team name.
      The URLs below use `<TEAM>` as the example team name.

   **Part B: create the Google OAuth client.**

   Do this once with your own Google account. Family members do nothing
   here.

   1. Open <https://console.cloud.google.com> and sign in.
   2. Open the project menu at the top. Select New Project. Enter the
      name `budget-app`. Select Create.
   3. Go to APIs and Services, then OAuth consent screen.
   4. Select Get started. Enter the app name `Budget` and your email as
      the user support email. Select External as the audience type. Enter
      your email as the contact email. Agree to the user data policy.
      Select Create.
   5. On the OAuth overview page, select Create OAuth client.
   6. Select Web application as the type. Enter the name `Budget`.
   7. Under Authorized JavaScript origins, add
      `https://<TEAM>.cloudflareaccess.com`, with your team name.
   8. Under Authorized redirect URIs, add
      `https://<TEAM>.cloudflareaccess.com/cdn-cgi/access/callback`, with
      your team name.
   9. Select Create. Copy the client ID and the client secret.

   Google warns that any Gmail address can pass its sign-in when the
   audience type is External. That is expected. The Access policy in the
   next part decides who reaches the app.

   **Part C: connect Google in Cloudflare.**

   1. Open Zero Trust > Integrations > Identity providers.
   2. Select Add new identity provider, then Google.
   3. Paste the client ID into the App ID field. Paste the client secret
      into the Client secret field. Select Save.
   4. Select Test on the Google entry. A Google sign-in window opens.
      A successful sign-in confirms the connection.

7. Create an Access application under Zero Trust > Access controls >
   Applications. Make a self-hosted application for `<HOST>`.
   The policy allows the Google email addresses of the two users. Copy the
   real addresses from `db/seeds/local.sql`: the first two map to Alex, and
   the last one maps to Sam. Copy the application audience tag (AUD) into
   `BUDGET_ACCESS_AUDIENCE` in `~/budget/.env`.

8. In the application Authentication settings, select only Google as the
   identity provider and turn on Apply instant authentication. Family
   members then go straight from the site to the Google sign-in, with no
   Cloudflare login page in between. The team-wide One-time PIN method can
   stay on; it never appears for this application.

9. Reload and restart the services:

   ```sh
   systemctl --user daemon-reload
   systemctl --user restart budget
   ```

## Flags and environment

| Flag | Environment | Meaning |
| --- | --- | --- |
| `--cf-team` | `BUDGET_ACCESS_TEAM_DOMAIN` | Team domain. Both team and audience enable the guard. |
| `--cf-aud` | `BUDGET_ACCESS_AUDIENCE` | Application audience tag (AUD). |
| `--dev-trust-local` | `BUDGET_DEV_TRUST_LOCAL` | Let a request with no token pass. Development only. Never enable on the public service. |

## Checks

- `curl https://<HOST>/api/v1/accounts` without a token returns
  HTTP 401 with `{"error":{"code":"unauthorized",...}}`.
- The same URL in a browser asks for the Google sign-in and then shows the app.
- A CLI tool on the server keeps working, because it talks to the database
  directly, not over HTTP.

## Version 0.2: Plaid

- Add these settings to `~/budget/.env`:
  - `BUDGET_PLAID_ENABLED=1`
  - `BUDGET_PLAID_ENV=production`
  - `BUDGET_PLAID_CLIENT_ID`
  - `BUDGET_PLAID_SECRET`
  - `BUDGET_PLAID_WEBHOOK_URL`
  - `BUDGET_PLAID_REDIRECT_URI`
  - `BUDGET_PLAID_TOKEN_KEY`
  - `BUDGET_PLAID_MAX_ITEMS=2`
- Keep `BUDGET_PLAID_ENABLED=0` until the Cloudflare bypass works.
- Create a second Access application for `<HOST>` with path `/api/v1/plaid/webhook`. Use a Bypass policy for Everyone.
- Keep Access on every other path and method. The Go server also enforces POST on the webhook route.
- The Go server verifies the Plaid JWT and body hash.
- The app sends the webhook URL in `/link/token/create`. A Dashboard webhook is not necessary for Transactions. Set the redirect URI only if OAuth is enabled.
- Back up the token key separately from the database. Restore the key before the database.
- To roll back, set `BUDGET_PLAID_ENABLED=0` and restart. Keep the Plaid tables.
- Check that the webhook path is reachable and rejects a bad JWT. Check that every other route still returns HTTP 401 without an Access token.

## Local development

Run the server with the dev flag and `npm run dev` in another terminal:

```sh
budget serve --dev-trust-local
```

The flag lets requests with no token pass. The public service never sets it.
