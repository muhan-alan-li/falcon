# Deployment

The app runs on a home server behind a Cloudflare Tunnel. Access is the one
entry point. The build is in `architecture.md`. The API is in `api.md`.

## Shape

```text
Browser ── HTTPS ──> Cloudflare (<HOST>)
                     │  Access policy: Google sign-in + allow-list
                     v
                 cloudflared (home server, outbound)
                     │  http, loopback only
                     v
                 budget serve --addr 127.0.0.1:8080
```

The server has one listener, on loopback. `serve` refuses any other address,
unless the access guard is on. No device on the local network reaches the app.
Every request arrives through the tunnel, so every request meets the Access
policy. The `budget` CLI commands read the database directly and need no token.

## Install

1. Install `cloudflared`
   (<https://developers.cloudflare.com/cloudflare/one/connections/connect-networks/downloads/>),
   then create the tunnel and the DNS route. Follow
   <https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/get-started/>.
   Copy `deploy/cloudflared/config.example.yml` to `~/.cloudflared/config.yml`
   and replace `<TUNNEL-ID>` and `<HOST>`.

2. Install the two units:

   ```sh
   mkdir -p ~/.config/systemd/user
   cp deploy/budget.service deploy/budget-cloudflared.service ~/.config/systemd/user/
   systemctl --user daemon-reload
   systemctl --user enable --now budget-cloudflared
   ```

3. Write the seed file and apply it:

   ```sh
   cp db/seeds/local.example.sql db/seeds/local.sql   # real names and emails
   make seed
   ```

4. Connect Google as the identity provider and create a self-hosted Access
   application for `<HOST>`. Follow
   <https://developers.cloudflare.com/cloudflare-one/identity/idp-integration/google/>
   and
   <https://developers.cloudflare.com/cloudflare-one/applications/configure-apps/self-hosted-apps/>.
   Turn on Apply instant authentication, so a visitor goes straight to the
   Google sign-in. Google warns that any Gmail address passes its sign-in when
   the audience type is External. That is expected. The Access policy decides
   who reaches the app.

5. Create `~/budget/.env`, mode 600:

   ```text
   BUDGET_ACCESS_TEAM_DOMAIN=<TEAM>.cloudflareaccess.com
   BUDGET_ACCESS_AUDIENCE=<APPLICATION-AUD-TAG>
   BUDGET_ALLOWED_EMAILS=<email-1>,<email-2>,<email-3>,<email-4>
   ```

   `BUDGET_ALLOWED_EMAILS` holds every address in the seed file. The reasons are
   in the README. The server refuses to start when the list is empty, unless
   `--dev-trust-local` is set.

6. Start the service, then run the checks:

   ```sh
   systemctl --user restart budget
   ```

## Settings

| Flag | Environment | Meaning |
| --- | --- | --- |
| `--addr` | `BUDGET_ADDR` | Listen address. Default `127.0.0.1:8080`. |
| `--data-dir` | `BUDGET_DATA_DIR` | Data directory. Default `./data`. |
| `--cf-team` | `BUDGET_ACCESS_TEAM_DOMAIN` | Team domain. Both team and audience enable the guard. |
| `--cf-aud` | `BUDGET_ACCESS_AUDIENCE` | Application audience tag (AUD). |
| `--allowed-emails` | `BUDGET_ALLOWED_EMAILS` | Comma-separated emails that may use the app. Empty stops the server, unless dev-trust is on. |
| — | `BUDGET_CONNECTIONS_EMAILS` | Comma-separated emails that see the Connections view. Other users see the Import view. |
| `--dev-trust-local` | `BUDGET_DEV_TRUST_LOCAL` | Let a request with no token pass. Development only. |
| `--dev-user` | `BUDGET_DEV_USER` | The email that a request without a token acts as. Use it with `--dev-trust-local`. |

## Plaid settings

| Environment | Meaning |
| --- | --- |
| `BUDGET_PLAID_ENABLED` | `1` turns Plaid on. The default is `0`. |
| `BUDGET_PLAID_ENV` | `production`, or `sandbox` for test work. |
| `BUDGET_PLAID_CLIENT_ID` | Plaid client ID. |
| `BUDGET_PLAID_SECRET` | Plaid secret. |
| `BUDGET_PLAID_WEBHOOK_URL` | `https://<HOST>/api/v1/plaid/webhook`. |
| `BUDGET_PLAID_REDIRECT_URI` | Set it only if OAuth is enabled. |
| `BUDGET_PLAID_TOKEN_KEY` | Base64 of 32 bytes. It seals every access token. Generate it once with `head -c 32 /dev/urandom \| base64`. |
| `BUDGET_PLAID_MAX_ITEMS` | Non-revoked Items per user. The default is 2. |
| `BUDGET_PLAID_SYNC_INTERVAL` | Timer period. The default is `6h`. |

Order of work:

1. Add the settings with `BUDGET_PLAID_ENABLED=0`.
2. Create a second Access application for `<HOST>` with path
   `/api/v1/plaid/webhook` and a Bypass policy for Everyone. Keep Access on every
   other path and method.
3. Set `BUDGET_PLAID_ENABLED=1` and restart.

Notes:

- Store a copy of `BUDGET_PLAID_TOKEN_KEY` away from the database. Restore the
  key before the database. A lost key makes every Item unusable.
- The app sends the webhook URL in `/link/token/create`. A Dashboard webhook is
  not necessary for Transactions.
- To roll back, set `BUDGET_PLAID_ENABLED=0` and restart. Keep the Plaid tables.

## Checks

- `curl https://<HOST>/api/v1/accounts` without a token returns HTTP 401 with
  `{"error":{"code":"unauthorized",...}}`.
- A signed-in email outside `BUDGET_ALLOWED_EMAILS` returns HTTP 403 with
  `{"error":{"code":"not_allowed",...}}`.
- A signed-in email with no row in `user_emails` returns HTTP 403 with
  `{"error":{"code":"not_provisioned",...}}`.
- The webhook path rejects a bad JWT. Every other route still returns HTTP 401.
- `ss -ltnp` shows one listener, `127.0.0.1:8080`.
- The same URL in a browser asks for the Google sign-in and then shows the app.
