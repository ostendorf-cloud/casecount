# casecount

The skills apply and are not repeated here.

Ask the user by the skill `ask-user`: through the question tool, not as text at the end of a message. A run without a person returns the question and does not guess.

Casecount tracks equipment for event crews. `CONCEPT.md` says what it does and what it leaves out.

## Commands

- `task setup`: install the pinned tools and switch on the git hooks.
- `task check`: every check, in parallel. `task --list` names them, one `check:<name>` each.
- `task fmt`: format Go, Python and the web app.
- `task gitignore:sync`: render the managed region of the `.gitignore` again.
- `task generate` updates sqlc, Go API bindings and TypeScript types.
- `task dev` and `task dev:web` run the API and Nuxt with reload.
- `task up` builds and starts the Compose stack. `task down` keeps the volume.
- `task build` builds the binaries and the static site. `task image` builds the local images.

## Components

A feature covers the OpenAPI contract and both generated clients, Go server, database migrations and queries, web app in English and German, Compose and images, tests, README.md and CONCEPT.md. Keep the settings reference in README.md.

## Constraints

- Use `db.InUserTx` for warehouse operations. Filter by business as well.
- The migration role owns the tables. The API and accounts-go have separate serving roles.
- The browser uses its own origin. Keep the stub confined to development and tests.
- See [the stock decision](decisions/0001-stock-is-units-or-counted-changes.md) before changing quantities or adding reservations.
