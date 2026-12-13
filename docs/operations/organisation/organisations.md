---
title: organisations
type: reference
tags: [crew_system, operations, entity, organisation, tenant]
sources: []
related: [_index.md, ../staff/absence.md, ../../configuration.md, tenancy.md, income-and-costs.md, organisation-incomes.md, ../points/points.md, ../schema.md, ../_todo.md, ../staff/absences.md, ../access/memberships.md, ../catalog/product-categories.md, ../economics/periods.md, ../economics/costs-tables.md]
updated: 2026-12-02
stable: false
---

# organisations

One coffee business, and the tenant boundary. Every other row in the system reaches an organisation,
directly or through a point — see [tenancy](tenancy.md).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `name` | `VARCHAR(100) NOT NULL` | |
| `description` | `TEXT` | |
| `is_active` | `BOOLEAN NOT NULL DEFAULT true` | |
| `vacation_days_per_year` | `SMALLINT NOT NULL DEFAULT 24` | Calendar days of paid vacation a person accrues per year — see [absence](../staff/absence.md#the-vacation-balance) |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

## Rules

- **An organisation is never deleted, only deactivated.** Orders, movements and reports reference it
  for as long as they exist
- **It carries no currency.** See below
- `CHECK (vacation_days_per_year >= 0)`

## Currency is an environment setting

One currency for a whole deployment, read from configuration rather than stored against a business.

**The consequence is a boundary of the product, not of the schema:** one installation serves
businesses trading in one currency, and a coffee shop in another country needs another installation.
Nothing about tenancy changes — an organisation is still where one business ends — but the set of
businesses one deployment can hold is narrower than it looked.

Currency never reached the design discussion at all, because a single business does not need to say
what it trades in. It surfaced on the first table, which is the ordinary way of things.

## No timezone here

Only points have one. A sale belongs to the day of its point, that day belongs to a month, and an
organisation's month is the union of its points' months — so a sale never lands in one month at a
point and another at the organisation.

Nothing is left for an organisation's timezone to govern. The close is attempted on the fifth of the
following month, days away from any midnight, so the boundary it would have decided does not
matter — see [month-close](../economics/month-close.md).

## Settings are columns, and are data

**The first setting is the vacation norm**, `vacation_days_per_year`, decided 2026-12-02. It differs
between businesses — by country and by contract — so it is data rather than
[configuration](../../configuration.md). It is a value, not a practice: every business accrues
vacation the same way, only the number differs — see
[concept](../overview/concept.md#an-opinionated-product).

**Settings live as columns on this table.** A table beside it would be a second row to keep in step
for one number; it is worth reconsidering only when settings grow into a group of their own.

The one earlier candidate — the cabinet's colours and mark — is gone: there is no per-network
branding anywhere, see [cabinet](../customers/cabinet.md).

## Not modelled

A legal name, a registration number and an address.
