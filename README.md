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

**[📚 Documentation](https://docs.casecount.de/)** · **[🤝 Contributing](CONTRIBUTING.md)** · **[🔒 Security](SECURITY.md)**

</div>

---

## ✨ What it is

Casecount helps event crews keep a warehouse inventory. Track each mixer by number and record cables by quantity.

Use numbered units for gear whose condition matters. A defective unit stays in the owned total. A retired unit leaves both totals. For counted stock, record a signed change with a reason. The history stays intact when you archive and restore equipment.

## Plan a job

In **Jobs**, enter the first and last day, including any days for preparation and return. Create a draft, add a place and notes, then search for equipment under **Add to packing list**. Each type has one quantity. You can pick ready units within that quantity. Save the list to keep your changes.

A draft shows what would be free. Confirmation reserves the equipment for both dates and every day between them. **Free** on the equipment pages is current usable stock minus the largest daily combined demand in the chosen range. Two jobs on separate days can use the same equipment. On a packing list the free figure excludes that job so you can compare it with your request.

Check the names and dates on shortage warnings and the numbers on duplicate or unavailable picks. Each job appears with its dates at the first interval it affects for each warning kind and unit. Those dates also show which later intervals it affects. Use **Next page** to review additional entries before choosing **Confirm anyway**. If the conflicts change, review them again. Free stock can go below zero. Record losses and defects as usual. The warehouse shows affected jobs, and warnings stay on the list until resolved.

Tick **Packed** for each completed line and save. Use **Print packing list** for a paper copy. Packing leaves the reservation in place. Canceling releases it, and reopening creates a draft of the same job. Reservations end after the last day.

## Move numbered units

Create **Warehouse locations** in Equipment. Open **Location and history** on a numbered unit to designate a case or rack, pack a child, move the load or send it to service. On a confirmed list, open **Equipment handover** and review the contents and extras before checkout. Check in any subset and mark exceptions. Missing units stay with the job until recovery or recorded loss. Settle all units before changing reservations or canceling. Counted items stay on the list.

Daily demand includes the greater of each booking and the ready units actually out for it. Early departures, overdue and missing units and service also reduce free stock from today in UTC. A defective return changes condition. A sale or loss retires the unit.

## 🚀 Quick start

Use a private development machine with mise and Podman Compose. For Docker Compose set `COMPOSE="docker compose"`. The local database trusts connections on the Compose network and the loopback port. The stub signs anyone in as the demo account. Use only test data.

1. Run `mise install`, then `mise exec -- task setup`. The commands below assume mise is active.
2. Run `task up` with OpenSSL installed. Trust the generated loopback certificate `.tmp/tls/local.pem` in a separate development browser profile and open <https://127.0.0.1:3000/en-US/sign-in>. The certificate lasts 30 days. Keep `.tmp/tls/local.key` private.
3. Sign in, choose **Add equipment**, name a mixer and save. Add three units and mark one defective. Expect three owned and two usable.
4. Add cable as **Counted stock**. Record a purchase of 12 and a loss of -2. Reload the page to see 10.
5. Run `task down` to stop and keep the data. A later `task up` uses the same volume. **`task reset` deletes the local database.**

## Check page layouts

Run `task setup` and install `libnss3-tools` on Linux for `certutil`. Run `task check:web-layout` to build the app and measure both languages in Chromium against a temporary HTTPS server and PostgreSQL database. The test checks the root redirect separately because it has no stable page. Failed measurements save PNG files under `apps/app/test-results/layout/`.

## Team access

Open the menu under your name. **Your account** saves language and theme changes immediately in this browser. You can still open it after removal to verify your identity and confirm account deletion. Under **Settings → Members**, owners confirm role changes and removals. Choose **Leave business** and confirm to leave.

In **Settings → Invitations**, an owner can create a seven-day, single-use invitation. Send the link privately to the person whose verified email you entered. To try the demo, invite `warehouse@example.org` and visit <https://127.0.0.1:8081/demo/warehouse> in another browser profile before opening the link there. Use <https://127.0.0.1:8081/demo/crew> to switch back.

Owners and office staff can [prepare job quotes](docs/02.guides/4.jobs.md) from saved packing lists. Set a daily rate on each rental type. Without a connection, contacts and quotes stay local. For draft handover, configure the [API connection](docs/04.reference/2.settings.md) to Solobill v0.7.0 or later. Each confirmed job can create one draft. Review, number and issue it in Solobill.

Owners manage all actions. Office plans jobs. Warehouse maintains equipment and packs jobs. Read only can view inventory and jobs. Appoint another owner before the last owner leaves or deletes their account. Removal ends business access even for signed-in people. Deletion disables the Casecount account and queues profile cleanup. Stock history, notes and provider accounts remain. Unaccepted addressed links remain usable until expiry or revocation.

## ⚙️ Settings

Serve the app and `/v1` on one origin. Register `<PUBLIC_URL>/v1/auth/callback` and `<PUBLIC_URL>/v1/oidc/crew/callback` with Keycloak. Configure a confidential client for the authorization code flow with PKCE and verified email claims. Set `CASECOUNT_OWNER_EMAIL` for migration. Only that verified address can claim initial ownership. A later migration keeps the original choice. Stop old replicas before migrating. Existing members other than the designated owner get warehouse access.

See the settings for each command and image in [English](docs/04.reference/2.settings.md) or [German](docs/de/04.reference/2.settings.md). Keep migration credentials out of the serving process.

Compose publishes the stub on loopback port 8081 and PostgreSQL on 5432.

## 📚 Documentation

Run `task dev:docs` for a live preview at <http://127.0.0.1:3100/>. Stop the Compose stack first because `task up` serves the static site on the same port. The root selects the browser language and falls back to English.

Run `task build:docs` to generate the site from `docs/`, `docs/de/` and `api/openapi.yaml`. The output in `apps/docs/.output/public` uses the image placeholders in `build/docs/build.env`. Run the documentation checks without containers with the following commands.

```sh
task --parallel check:docs-i18n check:docs-links check:docs-build check:docs-lint check:docs-test check:docs-typecheck
go test ./internal/config -run TestSettingsReference
```

For the docs image, set `STATIC_SERVER_PUBLIC_URL` to the public address including any path, for example `https://docs.casecount.de`. Set `STATIC_SERVER_VAR_IMPRINT_URL` to `https://simon-ostendorf.de/imprint` and `STATIC_SERVER_VAR_PRIVACY_URL` to `https://simon-ostendorf.de/privacy`. Compose uses `DOCS_SITE_URL`, `IMPRINT_URL` and `PRIVACY_URL` for these settings. Restart the container after changing them.

## 🗄️ PostgreSQL

Use PostgreSQL 18. Create the roles in [roles.sql](build/postgres/roles.sql) for the target database and set separate credentials. Run `casecount migrate` before `casecount serve`. Back up both schemas together.

| Role | Access |
| --- | --- |
| `casecount_migrate` | Owns tables and has BYPASSRLS for migration and the membership function. |
| `casecount_app` | Uses the public schema under forced row-level security. Can only append to stock history. |
| `casecount_accounts` | Uses the accounts-go tables in `accounts_go` for sign-in and sessions. |

## 🛠️ Development

Run `task dev` for the API on loopback port 8080 with reload and `task dev:web` in another terminal for Nuxt on port 3000. Stop the built stack first. See [Contributing](CONTRIBUTING.md) for checks.

## Public site

Run `task dev:landing` and open <http://127.0.0.1:3200/en-US/> or <http://127.0.0.1:3200/de-DE/>. For the built site with fictional operator details, stop the preview and run `task up`. Compose serves the landing page on port 3200. The private app requires the home network or VPN.

For a separate preview with startup substitution, run the following from the repository root and open <http://127.0.0.1:3200/>. The root selects the first supported language or English. Without JavaScript it offers both links. Both languages have local `imprint/` and `privacy/` pages. See the [landing settings](docs/04.reference/2.settings.md) for all operator fields and optional privacy sections.

```sh
task build:landing
static-server serve --manifest build/landing/static-server.yaml \
  --listen 127.0.0.1:3200 --public-url http://127.0.0.1:3200 \
  --var operator_name="Demo Crew" --var operator_street="Example Street 1" \
  --var operator_city="Example City" --var operator_postal_code=12345 \
  --var operator_email=crew@example.org --var privacy_self_hosting=yes \
  apps/landing/.output/public
```

To refresh the local job pictures after an app change, run these commands. Playwright opens the built job editor with fictional responses and writes both WebP files to `apps/landing/public`. Check the lines and availability in both languages before committing.

```sh
task build:web
pnpm --dir apps/landing exec playwright install chromium
pnpm --dir apps/landing exec node scripts/capture.mjs
task --parallel check:landing-build check:landing-i18n check:landing-links check:landing-lint check:landing-test check:landing-typecheck
```

## Self-hosting

The [Helm chart](charts/casecount/README.md) runs the API and web app on one origin. Set `publicUrl`, `migrate.ownerEmail`, OIDC settings and initial business name. Reference four existing Secrets for the three database roles and OIDC client. The migration hook runs before installation and upgrade. The API gets only the serving roles. The infrastructure repository manages DNS, TLS, credentials, the database, backups and rollout.

## Releases

Before the first release, confirm installation in a real cluster and access for the release GitHub App. Configure `GH_APP_RELEASE_CLIENT_ID` and `GH_APP_RELEASE_PRIVATE_KEY` with write access to contents, issues and pull requests. Merging the release-me pull request approves the release. The main workflow builds the API, app and landing images for Linux amd64 and arm64 with provenance and SBOMs. It signs all three indexes and the OCI chart with Cosign before publishing the draft. To resume an interrupted release, run the release workflow on main with the existing release tag. It preserves published versions.

After the first release, make all four packages public. In a shell without registry credentials, set `VERSION` to the release version without the leading v and verify anonymous access, both platforms and signatures. Compare the signed digests with those reported by Docker and Helm.

```sh
registry=ghcr.io/ostendorf-cloud
for component in api app landing; do
  docker buildx imagetools inspect "$registry/casecount-$component:$VERSION"
done
helm pull "oci://$registry/charts/casecount" --version "$VERSION"
for package in casecount-api casecount-app casecount-landing charts/casecount; do
  cosign verify "$registry/$package:$VERSION" \
    --certificate-identity https://github.com/ostendorf-cloud/casecount/.github/workflows/release.yaml@refs/heads/main \
    --certificate-oidc-issuer https://token.actions.githubusercontent.com
done
```

Infrastructure deploys the public site separately from the chart. Set `STATIC_SERVER_PUBLIC_URL=https://casecount.de`, route to port 3000 and probe `/healthz`. After release, resolve the Linux amd64 and arm64 index for `ghcr.io/ostendorf-cloud/casecount-landing:<version>`. Verify and pin the resulting digest in infrastructure.

```sh
image=ghcr.io/ostendorf-cloud/casecount-landing
digest=$(docker buildx imagetools inspect "$image:$VERSION" --format '{{.Manifest.Digest}}')
cosign verify "$image@$digest" \
  --certificate-identity https://github.com/ostendorf-cloud/casecount/.github/workflows/release.yaml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com &&
  printf '%s@%s\n' "$image" "$digest"
```
