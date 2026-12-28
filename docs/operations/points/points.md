---
title: points, point_hours
type: reference
tags: [crew_system, operations, entity, points, capabilities, timezone]
sources: []
related: [_index.md, point.md, ../staff/timesheet.md, ../economics/profit.md, capabilities.md, ../organisation/organisations.md, ../selling/order.md, ../economics/month-close.md, ../schema.md, ../_todo.md, ../access/memberships.md, ../staff/shifts.md, ../access/sessions.md, ../selling/orders.md, ../catalog/product-point-prices.md, ../economics/costs-tables.md, ../stock/stock-balances.md, ../access/rights-and-roles.md, ../../web/organisation.md, ../../web/schedule.md, ../stock/_index.md, ../transfers/shipments.md, ../stock/inventories.md]
updated: 2026-12-28
stable: false
---

# points, point_hours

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
| `orders_on_site` | `BOOLEAN NOT NULL DEFAULT false` | Serves guests here |
| `orders_takeaway` | `BOOLEAN NOT NULL DEFAULT false` | Sells to guests to take away |
| `orders_shipment` | `BOOLEAN NOT NULL DEFAULT false` | Sends goods to other points and guests, and may be asked for them |
| `orders_to_stock` | `BOOLEAN NOT NULL DEFAULT false` | Makes goods into its stock |
| `opens_on` | `DATE NOT NULL` | The first day the point works; may lie in the future |
| `closes_on` | `DATE` | The first day it no longer works; null while it works |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

## Rules

- **A point is never deleted, only closed.** Orders, stock movements and balances reference it
  forever
- A point belongs to exactly one organisation and never moves between them
- **The timezone changes only before the point opens**, and **`opens_on` only while it is in the
  future**: either change after opening would move days already past. **A closed point does not
  reopen** — a coffee shop working again is a new point. **No shift on or after `closes_on`**, and a
  point cannot be closed from a date that already has shifts: the shifts are named — day, time and
  the employee's name, so whoever closes knows whom to move (2026-12-19) — and removed first; shifts before `opens_on` are allowed, for preparing the point. Decided 2026-12-13 — see
  [web](../../web/organisation.md#points)
- **Created, changed and closed with `org.points.edit`** — an organisation right, because the
  hours decide the point's share of shared costs. An employee sees the points their roles are held at
  without any right — see [rights-and-roles](../access/rights-and-roles.md#features-of-the-first-release)
- **A point is not closed with goods unsettled**: open requests, orders and shipments of the point, and a balance
  that is not zero, are named and refused. The goods are shipped to another point or counted to zero first. Decided
  2026-12-27
- It is also the subject a tablet authenticates as — see
  [authentication](../access/authentication.md)

## Order types are columns, not a table

Four flags — see [order types](capabilities.md) — rather than a table with a join. Decided 2026-12-27, the fourth added 2026-12-28; they
replace `sells_to_guests`, `sells_to_businesses`, `ships_to_points` and `produces`, which nothing used. The set is small, fixed, and read on very
nearly every request; a table would buy the ability to add a fifth without a migration and charge a
join for it every time.

If a fifth arrives it is a column.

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

A weekly schedule in one JSONB column of [point_hours](#point_hours) rather than seven rows, which
would buy nothing.

**Selling is not checked against them.** A shop that closes at 20:00 and rings up its last order at
20:05 must not be refused by its own till; hours describe when a place is open, they do not police
it. Which operations *are* checked against them is open, and the one certain case is a pickup time
for [ordering ahead](../customers/cabinet.md), which is deferred — see [_todo.md](../_todo.md).

**Staff read them twice.** A shift's default time for a weekday is the point's hours for it — see
[timesheet](../staff/timesheet.md#the-points-hours-give-the-defaults) — and a day the hours cover is a
working day when shared costs are distributed — see
[profit](../economics/profit.md#shared-costs-are-distributed-by-working-days). Decided 2026-12-03.

**The hours in force on a day are the ones read** — for that day's shift defaults and for whether it
was a working day — so a change never reaches back into past months.

A guest reading their history is the other reader: the address and the hours are what turns "bought
at Downtown" into somewhere they can go back to.

## A point works within a period

**`opens_on` and `closes_on` replace an active flag.** Decided 2026-12-13. A point is working on the
days from `opens_on` up to the day before `closes_on`, and only those days can be its working days
when shared costs are distributed — see
[profit](../economics/profit.md#shared-costs-are-distributed-by-working-days).

- **A point set up ahead of opening** — roles and a schedule prepared a month before — carries no
  shared costs until it opens
- **A closed point** stops carrying them from the day it closes, instead of for ever
- `CHECK (closes_on IS NULL OR closes_on > opens_on)`

## `point_hours`

The weekly opening hours of a point, and from when. Decided 2026-12-13: hours decide working days and
so money between points, and a change must not move months already shown.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | |
| `hours` | `JSONB NOT NULL` | The weekly schedule shown above |
| `starts_on` | `DATE NOT NULL` | In force from this day until the next row's |
| `created_by` | `UUID REFERENCES users(id)` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (point_id, starts_on)`. The hours in force on a day are the row with the latest
  `starts_on` not after it
- **A new point gets one row** from its `opens_on`
- **A change is a new row from today or a later day**; rows in force are not edited and none is added
  in the past — the same rule as [vacation_norms](../organisation/organisations.md#vacation_norms),
  a row from a later day replacing the row from that same day included
- **"Today" is the point's own day**, in its timezone — unlike a vacation norm, whose organisation
  has none. The same holds for `closes_on` and for `opens_on` being in the future. Decided 2026-12-14
- **Moving `opens_on` moves the hours with it**, which is allowed because no row is in force yet: the
  row in force on the new date starts on it — the earliest row, when the date moves earlier — and
  rows before it are removed. A point always has hours from its opening day. Decided 2026-12-14

## Not modelled

Contacts — a telephone number, a manager's name. Nothing described needs them.
