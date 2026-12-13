---
title: points
type: reference
tags: [crew_system, operations, entity, points, capabilities, timezone]
sources: []
related: [_index.md, point.md, ../staff/timesheet.md, ../economics/profit.md, capabilities.md, ../organisation/organisations.md, ../selling/order.md, ../economics/month-close.md, ../schema.md, ../_todo.md, ../access/memberships.md, ../staff/shifts.md, ../access/sessions.md, ../selling/orders.md, ../catalog/product-point-prices.md, ../economics/costs-tables.md, ../stock/stock-balances.md, ../stock/productions.md]
updated: 2026-12-07
stable: false
---

# points

A place where selling happens: a coffee shop, a kitchen, or both — see [point](point.md).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `name` | `VARCHAR(100) NOT NULL` | Unique on `(org_id, LOWER(name))` |
| `timezone` | `VARCHAR(64) NOT NULL` | IANA, e.g. `Europe/Vilnius` |
| `address` | `TEXT` | One line, as it is written on the sign |
| `latitude` | `NUMERIC(9,6)` | Optional, for a map |
| `longitude` | `NUMERIC(9,6)` | Optional |
| `hours` | `JSONB NOT NULL DEFAULT '{}'` | Weekly opening hours |
| `sells_to_guests` | `BOOLEAN NOT NULL DEFAULT false` | |
| `sells_to_businesses` | `BOOLEAN NOT NULL DEFAULT false` | |
| `ships_to_points` | `BOOLEAN NOT NULL DEFAULT false` | |
| `produces` | `BOOLEAN NOT NULL DEFAULT false` | Runs recipes as a document |
| `is_active` | `BOOLEAN NOT NULL DEFAULT true` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

## Rules

- **A point is never deleted, only deactivated.** Orders, stock movements and balances reference it
  forever
- A point belongs to exactly one organisation and never moves between them
- It is also the subject a tablet authenticates as — see
  [authentication](../access/authentication.md)

## Capabilities are columns, not a table

Four flags rather than a capability table with a join. The set is small, fixed, and read on very
nearly every request; a table would buy the ability to add a fifth without a migration and charge a
join for it every time.

If a fifth arrives it is a column. "Accepts cash" is the likeliest, and only if a
[till session](../_todo.md) is ever taken.

## A timezone, because a day has to end somewhere

Order numbers restart per point per day, lists show "today", and a month closes. None of that means
anything without knowing when a day ends at that point, and taking the server's date is how a coffee
shop in another country gets its takings split across two days. The legacy system this descends from
uses the process's UTC date and carries exactly that defect, documented.

A timezone sits on the point rather than the organisation because a network can cross one, and it
costs nothing to allow.

## A day belongs to a point, a month to an organisation

The point's timezone is the only one there is. A sale belongs to the day of its point, that day
belongs to a month, and an organisation's month is the union — see
[organisations](../organisation/organisations.md#no-timezone-here).

## Hours are reference data, checked by some operations

```json
{
  "monday":   {"open": "08:00", "close": "20:00"},
  "saturday": {"open": "09:00", "close": "18:00"}
}
```

A weekly schedule in one column rather than a table of seven rows, which would buy nothing.

**Selling is not checked against them.** A shop that closes at 20:00 and rings up its last order at
20:05 must not be refused by its own till; hours describe when a place is open, they do not police
it. Which operations *are* checked against them is open, and the one certain case is a pickup time
for [ordering ahead](../customers/cabinet.md), which is deferred — see [_todo.md](../_todo.md).

**Staff read them twice.** A shift's default time for a weekday is the point's hours for it — see
[timesheet](../staff/timesheet.md#the-points-hours-give-the-defaults) — and a day the hours cover is a
working day when shared costs are distributed — see
[profit](../economics/profit.md#shared-costs-are-distributed-by-working-days). Decided 2026-12-03.

A guest reading their history is the other reader: the address and the hours are what turns "bought
at Downtown" into somewhere they can go back to.

## Not modelled

Contacts — a telephone number, a manager's name. Nothing described needs them.
