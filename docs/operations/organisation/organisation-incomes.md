---
title: organisation_incomes
type: reference
tags: [crew_system, operations, entity, organisation, income]
sources: []
related: [_index.md, income-and-costs.md, organisations.md, ../economics/costs.md, ../economics/profit.md, ../schema.md]
updated: 2026-09-20
stable: false
---

# organisation_incomes

A recurring income of the organisation that is not the points' profit — brand licensing being the
case anticipated. See [income-and-costs](income-and-costs.md).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `name` | `VARCHAR(100) NOT NULL` | What it is |
| `amount` | `NUMERIC(12,2) NOT NULL` | Per month |
| `starts_on` | `DATE NOT NULL` | |
| `ends_on` | `DATE` | Null while it continues |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

## Rules

- **A change in amount is a new row, not an edit.** The current row is closed with an `ends_on` and
  another opens the day after. Editing the amount in place would move every month already reported
- `CHECK (ends_on IS NULL OR ends_on >= starts_on)`
- A month takes the row whose period covers it

## Why not one table with costs

A cost record ([costs](../economics/costs.md)) has the same shape — an amount, a period, an owner —
and the two could be one table with a direction. They are kept apart because every report would then
carry a sign on every row and a filter on every query, to save one table that is cheap.

Revisit if a third thing of the same shape appears.
