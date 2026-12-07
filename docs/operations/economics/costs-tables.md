---
title: costs, cost_categories, acquiring_rates
type: reference
tags: [crew_system, operations, entity, economics, costs, acquiring]
sources: []
related: [_index.md, costs.md, profit.md, periods.md, ../organisation/organisations.md, ../points/points.md, ../selling/orders.md, ../schema.md, ../access/memberships.md]
updated: 2026-12-07
stable: false
---

# costs, cost_categories, acquiring_rates

What a point or an organisation spends that is neither goods nor wages — see [costs](costs.md).

## `cost_categories`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `name` | `VARCHAR(100) NOT NULL` | Rent, utilities, acquiring, tax, depreciation |
| `is_active` | `BOOLEAN NOT NULL DEFAULT true` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

Flat, unique on `(org_id, LOWER(name))`. A report line reading "costs 2400" answers nothing.

## `costs`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `point_id` | `UUID REFERENCES points(id)` | **Null means the organisation carries it** |
| `category_id` | `UUID NOT NULL REFERENCES cost_categories(id)` | |
| `name` | `VARCHAR(100) NOT NULL` | |
| `kind` | `VARCHAR(10) NOT NULL` | `one_off` or `monthly` |
| `amount` | `NUMERIC(12,2) NOT NULL` | Once, or per month |
| `starts_on` | `DATE NOT NULL` | The date, or the first month |
| `ends_on` | `DATE` | `monthly` only; null while it continues |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `CHECK (kind = 'monthly' OR ends_on IS NULL)`
- `CHECK (ends_on IS NULL OR ends_on >= starts_on)`
- **A change to a `monthly` amount is a new row**, the old one closed the day before. Editing in
  place would move months already reported
- A month's total is the `one_off` rows dated in it plus the `monthly` rows whose period covers it

### Depreciation is the third shape and needs no fourth

A grinder at 2400 over two years is `monthly`, 100, with an `ends_on` twenty-four months out. There
is no asset table, no useful life and no method — see [costs](costs.md#depreciation-without-an-asset-register).

## `acquiring_rates`

The cost of selling, which is calculated rather than entered — see
[costs](costs.md#the-cost-of-selling-is-calculated-not-entered).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | It is a bank contract, not a local decision |
| `payment_method` | `VARCHAR(20) NOT NULL` | Matching `orders.payment_method` |
| `rate` | `NUMERIC(6,4) NOT NULL` | A fraction of turnover |
| `starts_on` | `DATE NOT NULL` | |
| `ends_on` | `DATE` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

Non-overlapping per method, enforced as for [employee_roles](../access/memberships.md#employee_roles):

```sql
EXCLUDE USING gist (
  org_id WITH =, payment_method WITH =,
  daterange(starts_on, COALESCE(ends_on, 'infinity'), '[]') WITH &&
)
```

The result is a line in the month report and **is not written back as a cost row** — a derived
figure kept as a fact is one that eventually disagrees with what it came from.
