---
status: accepted
date: 2026-12-29
---

# Track stock as units or counted changes

## Context

A crew needs to distinguish individual mixers but can pack any ten identical cables.

## Options

- A stored total can drift from unit conditions and stock history.
- A row per item requires the crew to identify every cable.
- One tracking method per type lets the warehouse choose how much detail it needs.

## Decision

Each type holds either numbered units or an append-only history of quantity changes. Compute totals on demand. Ready units are usable, defective units are still owned and retired units count toward neither total. For counted stock both totals equal the sum of changes.

## Consequences

Jobs reserve quantities of a type. For each day subtract reservations for that day from the usable quantity. The crew can choose individual units when packing.
