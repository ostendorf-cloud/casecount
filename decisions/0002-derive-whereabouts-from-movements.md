---
status: accepted
date: 2026-12-30
---

# Derive whereabouts from movements

## Context

A crew can move a case with its contents and return only part of a load. Another phone can retry a request after the destination has changed. A job reserves quantities by type under [the stock decision](0001-stock-is-units-or-counted-changes.md).

## Options

A separate current location and contents list would require every change to keep three records in sync. Summing reservations and checkouts would charge a booked unit twice.

## Decision

Use the highest accepted revision for each numbered unit. Record every affected descendant once, including its resulting parent and destination. Use server order within a business. Match the client UUID and canonical request before checking the job revision, affected membership and versions. Return the original receipt on replay.

For each type and job during its booking, charge the greater of the reserved quantity and ready units actually out, including missing units. From today in UTC, charge early departures until their booking, and service, missing and overdue units until resolved. Exclude the job itself when reviewing its plan.

## Consequences

Physical deductions change availability. Condition still determines ownership and usability. Counted equipment stays on the packing list. Outstanding units keep the booking fixed while notes and preparation can change.
