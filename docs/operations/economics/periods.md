---
title: periods
type: reference
tags: [crew_system, operations, entity, economics, month-close, reports]
sources: []
related: [_index.md, month-close.md, profit.md, costs-tables.md, ../access/people.md, ../organisation/organisations.md, ../schema.md, ../staff/absence.md, ../staff/absences.md]
updated: 2026-09-20
stable: false
---

# periods

One month of one organisation, and whether it is still open — see
[month-close](month-close.md).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `year` | `SMALLINT NOT NULL` | |
| `month` | `SMALLINT NOT NULL` | `CHECK (month BETWEEN 1 AND 12)` |
| `status` | `VARCHAR(8) NOT NULL DEFAULT 'open'` | `open` or `closed` |
| `costs_confirmed_at` | `TIMESTAMPTZ` | A person's word that the costs are complete |
| `costs_confirmed_by` | `UUID REFERENCES people(id)` | |
| `closed_at` | `TIMESTAMPTZ` | |
| `closed_by` | `UUID REFERENCES people(id)` | **Null when it closed on its own** |
| `forced` | `BOOLEAN NOT NULL DEFAULT false` | Closed despite an unmet condition |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (org_id, year, month)`
- **A closed period refuses writes** to everything it covers: orders, movements, work days, costs
  and prices as they stood. A correction is a document in the current period
- `closed_by` null and `forced` false is the ordinary case — the month met its conditions and shut
  itself. A row with `forced` true is a deliberate act and says who performed it

## There is no report table

The month report is not stored. Everything it reads is frozen the moment the period closes, so
recomputing it always gives the same answer, and a copy would be a second version of a number that
cannot drift — the objection raised against storing cost in an order line, and against a payroll
table.

The material cost of the month is part of that: calculated by walking the month's
[movements](../stock/stock-movements.md), stable because they are append-only and the period is
shut. If the walk ever proves too slow, a stored summary is safe **precisely because** its inputs
cannot change — which is what separates it from every derived value this design refused to keep.
