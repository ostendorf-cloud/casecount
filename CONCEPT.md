# Casecount

## Purpose

Before a crew packs for an event, it needs to know how much equipment it owns and how much works.

## Users

The warehouse team of one event technology business shares the inventory.

## What it does

Team members sign in, search equipment and record units or changes in quantity. They can mark a unit defective or retired. Archiving hides a type from the working list and preserves its history.

## What it does not do

- Job reservations need dates and packing lists. The usable quantity alone cannot promise availability for a date.
- Location tracking and checkout need a movement history. Stock records describe ownership only.
- Public rentals and billing fall outside the warehouse team's work.

## Basics

- Each business has its own inventory.
- Each type uses one tracking method.
- A numbered unit has a condition. Only ready units count as usable.
- Counted stock comes from a history of changes.
- Operators can host Casecount on their own server. The browser uses that server for both the app and the API.
- Casecount supplies images and a Helm chart. The infrastructure repository manages rollout.
