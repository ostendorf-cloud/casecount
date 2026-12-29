<div align="center">

<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/wordmark-dark.svg">
    <img src=".github/assets/wordmark.svg" alt="casecount" height="48">
  </picture>
</h1>

**Track equipment and see how much is ready to use.**

[![License](https://img.shields.io/badge/license-Elastic--2.0-00656e?style=flat-square&labelColor=24292f)](LICENSE)
[![CI](https://img.shields.io/github/actions/workflow/status/ostendorf-cloud/casecount/check.yaml?label=CI&style=flat-square&labelColor=24292f)](https://github.com/ostendorf-cloud/casecount/actions/workflows/check.yaml)
[![Scorecard](https://img.shields.io/ossf-scorecard/github.com/ostendorf-cloud/casecount?label=scorecard&style=flat-square&labelColor=24292f&color=00656e)](https://scorecard.dev/viewer/?uri=github.com/ostendorf-cloud/casecount)

**[📚 Documentation](#-settings)** · **[🤝 Contributing](CONTRIBUTING.md)** · **[🔒 Security](SECURITY.md)**

</div>

---

## ✨ What it is

Casecount helps event crews keep a warehouse inventory. Track each mixer by number and record cables by quantity.

Use numbered units for gear whose condition matters. A defective unit stays in the owned total. A retired unit leaves both totals. For counted stock, record a signed change with a reason. The history stays intact when you archive and restore equipment.

## 🚀 Quick start

Use a private development machine with mise and Podman Compose. For Docker Compose set `COMPOSE="docker compose"`. The local database trusts connections on the Compose network and the loopback port. The stub signs anyone in as the demo account. Use only test data.

1. Run `mise install`, then `mise exec -- task setup`. The commands below assume mise is active.
2. Run `task up` and open <http://127.0.0.1:3000/en-US/sign-in>.
3. Sign in, choose **Add equipment**, name a mixer and save. Add three units and mark one defective. Expect three owned and two usable.
4. Add cable as **Counted stock**. Record a purchase of 12 and a loss of -2. Reload the page to see 10.
5. Run `task down` to stop and keep the data. A later `task up` uses the same volume. **`task reset` deletes the local database.**

## ⚙️ Settings

Serve the app and `/v1` on one origin. Register `<PUBLIC_URL>/v1/auth/callback` with Keycloak. Configure a confidential client for the authorization code flow with PKCE and verified email claims. Everyone on the address list has the same rights in the one business. Reload the service after changing settings. It checks the current list on every request.

The API reads the following names with the prefix `CASECOUNT_`. For each database URL and the client secret, supply the value directly or set the corresponding `_FILE` variable to a mounted file path. Keep migration credentials out of the serving process.

| Setting | Meaning |
| --- | --- |
| `PUBLIC_URL` | Browser origin without a trailing slash. HTTPS except on loopback. |
| `ALLOWED_HOSTS` | Comma-separated Host values including nonstandard ports. Defaults to the public host. |
| `ALLOWED_EMAILS` | Comma-separated verified addresses. |
| `OIDC_ISSUER` | Keycloak realm URL. HTTP only for loopback development with a local public origin. |
| `OIDC_NAME` | Provider name on the sign-in button, default Keycloak. |
| `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET` | Credentials for this client. |
| `DATABASE_URL`, `ACCOUNTS_DATABASE_URL` | PostgreSQL URLs for inventory and sessions. |
| `MIGRATE_DATABASE_URL`, `BUSINESS_NAME` | Migration connection and initial name. Existing businesses keep their names. |
| `LISTEN_ADDR`, `METRICS_ADDR` | API on `:8080` with `/healthz` and `/readyz`. Private `/metrics` listener on `:9090`. |
| `LOG_LEVEL` | debug, info (default), warn or error. |
| `SHUTDOWN_TIMEOUT`, `SHUTDOWN_DRAIN_DELAY` | Shutdown deadline (15s) and delay after readiness drops (0s). |
| `TRUSTED_PROXY_HEADER` | Optional client address header for sign-in limits. Set only behind a trusted proxy that supplies the last address. |

Static Server writes `/config.json` from `STATIC_SERVER_VAR_API_URL` (the same origin), `STATIC_SERVER_VAR_IMPRINT_URL` and `STATIC_SERVER_VAR_PRIVACY_URL`. Compose accepts `IMPRINT_URL` and `PRIVACY_URL` for the two legal links. It publishes the stub on loopback port 8081 and PostgreSQL on 5432.

## 🗄️ PostgreSQL

Use PostgreSQL 18. Create the roles in [roles.sql](build/postgres/roles.sql) for the target database and set separate credentials. Run `casecount migrate` before `casecount serve`. Back up both schemas together.

| Role | Access |
| --- | --- |
| `casecount_migrate` | Owns tables and has BYPASSRLS for migration and the membership function. |
| `casecount_app` | Uses the public schema under forced row-level security. Can only append to stock history. |
| `casecount_accounts` | Uses the accounts-go tables in `accounts_go` for sign-in and sessions. |

## 🛠️ Development

Run `task dev` for the API on loopback port 8080 with reload and `task dev:web` in another terminal for Nuxt on port 3000. Stop the built stack first. See [Contributing](CONTRIBUTING.md) for checks.
