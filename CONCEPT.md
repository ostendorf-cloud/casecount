# Casecount

## Purpose

Before a crew packs for an event, it needs to know how much equipment it owns and how much works and what is free for the event.

## Users

The warehouse team of one event technology business shares the inventory.

Owners invite members and assign access. Office plans jobs, Warehouse maintains equipment and packs jobs, and Read only can inspect both. Owners can also do all of this work.

## What it does

The public introduction at [casecount.de](https://casecount.de/) shows a sample job in German and English. It links to the [private app](https://app.casecount.de/) and [documentation](https://docs.casecount.de/). It reads no warehouse data.

People can leave a business or delete their Casecount account once another active owner can take over. Equipment and anonymous stock history remain. The identity provider manages its own accounts.

Team members sign in, search equipment and record units or changes in quantity. They can mark a unit defective or retired. Archiving hides a type from the working list and preserves its history.

Crews plan jobs, pick numbered units, mark lines packed and print packing lists. Confirmed jobs reserve quantities for whole days. A crew can accept shortages and competing picks after reviewing the conflicts. Drafts and canceled jobs reserve nothing.

Crews nest numbered units in cases and racks, place them at warehouse locations, check them out to confirmed jobs and record partial returns. The latest movement determines whereabouts. Missing units remain outstanding. Service, early departures, extras and overdue units affect availability. Condition determines ownership and usability.

Owners and office staff prepare net quotes from rentable packing lines. Chargeable days default to all job days. Overrides and discounts leave stock and reservations unchanged. A business uses local customers or selects existing customers from its configured Solobill business. Staff explicitly send a confirmed job as one draft. A manual retry uses the saved destination and request. Solobill handles validity, numbering and issue.

## What it does not do

- Counted stock stays on packing lists without physical tracking.
- Crews include preparation and return in the dates they choose. There are no hourly bookings or automatic buffers.
- Public rentals and billing fall outside the warehouse team's work.

## Basics

- Each business has its own inventory.
- Each type uses one tracking method.
- A numbered unit has a condition. Only ready units count as usable.
- Counted stock comes from a history of changes.
- Operators can host Casecount on their own server. The browser uses that server for both the app and the API.
- Casecount supplies images and a Helm chart. The infrastructure repository manages rollout.
