# casecount

The skills apply and are not repeated here.

Ask the user by the skill `ask-user`: through the question tool, not as text at the end of a message. A run without a person returns the question and does not guess.

Casecount tracks equipment and plans jobs for event crews. Confirmed jobs reserve quantities for inclusive calendar days. Picks and packed marks add no reservations. `CONCEPT.md` says what it does and what it leaves out.

## Commands

- `task setup`: install tools and enable hooks.
- `task check`: every check, in parallel. `task --list` names them, one `check:<name>` each.
- `task fmt`: format Go, Python, app and landing.
- `task gitignore:sync`: render the managed region of the `.gitignore` again.
- `task generate` updates sqlc, Go API bindings and TypeScript types.
- `task dev` and `task dev:web` run the API and Nuxt with reload.
- `task dev:docs` previews the documentation. `task build:docs` generates it for the image.
- `task dev:landing` and `task build:landing` preview and generate the site.
- `task up` builds and starts the Compose stack. `task down` keeps the volume.
- `task build` builds the binaries and all three static sites. `task image` builds the local images.

## Components

A feature covers the OpenAPI contract and both generated clients, Go server, database migrations and queries, web app and public landing page in English and German, Compose and images, the Helm chart and release workflow, tests, README.md and CONCEPT.md. Update the English pages in `docs/` and German pages in `docs/de/` together, including the settings reference. Run `check:docs-i18n`, `check:docs-links`, `check:docs-build`, `check:docs-lint`, `check:docs-test`, `check:docs-typecheck` and `check:go-test` with Task. The Go tests compare both settings tables with the loader.

## Constraints

- Use `db.InUserTx` for warehouse operations. Filter by business as well.
- The migration role owns the tables. The API and accounts-go have separate serving roles.
- The browser uses its own origin. Keep the stub confined to development and tests.
- See [the stock decision](decisions/0001-stock-is-units-or-counted-changes.md) before changing quantities or adding reservations.
- [Movements](decisions/0002-derive-whereabouts-from-movements.md) track numbered units only. Lock business before jobs and products.

## Deployment

- Keep chart settings, probes and external Secret references aligned with the API and static server. Only the migration hook gets the owner URL.
- Run `task generate:chart` after editing values. Run `check:chart-lint`, `check:chart-unittest`, `check:chart-kubeconform` and `check:chart-docs` with Task. CI runs `check:chart-install` on privileged k3s.
- Release the API, app and landing images and the chart. Rollout belongs to infrastructure.
