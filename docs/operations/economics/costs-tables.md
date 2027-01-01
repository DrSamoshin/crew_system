---
title: costs, cost_categories, equipment, acquiring_rates
type: reference
tags: [crew_system, operations, entity, economics, costs, acquiring]
sources: []
related: [_index.md, point-economics.md, costs.md, profit.md, periods.md, ../organisation/organisations.md, ../points/points.md, ../selling/orders.md, ../schema.md, ../access/memberships.md, equipment.md, ../selling/order-transactions.md]
updated: 2027-01-01
stable: false
---

# costs, cost_categories, equipment, acquiring_rates

What a point or an organisation spends that is neither goods nor wages — see [costs](costs.md)
and [equipment](equipment.md).

## `cost_categories`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `name` | `VARCHAR(100) NOT NULL` | Rent, utilities, repairs, service |
| `is_active` | `BOOLEAN NOT NULL DEFAULT true` | `false` is hidden: not offered, kept on its costs |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

Flat, unique on `(org_id, LOWER(name))`. A report line reading "costs 2400" answers nothing.

## `costs`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `point_id` | `UUID REFERENCES points(id)` | **Null means the organisation carries it**, or that `equipment_id` decides |
| `equipment_id` | `UUID REFERENCES equipment(id)` | The item it is for. Then the point is where the item stands |
| `category_id` | `UUID NOT NULL REFERENCES cost_categories(id)` | |
| `name` | `VARCHAR(100) NOT NULL` | |
| `kind` | `VARCHAR(10) NOT NULL` | `one_off` or `recurring` |
| `period_months` | `SMALLINT` | `recurring` only: 1, 3, 6 or 12 |
| `amount` | `NUMERIC(12,2) NOT NULL` | Once, or per period, as billed |
| `starts_on` | `DATE NOT NULL` | The date, or the first day |
| `ends_on` | `DATE` | `recurring` only; null while it continues |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `CHECK (kind = 'recurring' OR (ends_on IS NULL AND period_months IS NULL))`
- `CHECK (kind = 'one_off' OR (period_months IS NOT NULL AND period_months IN (1, 3, 6, 12)))` — a
  recurring cost always has a period, and `NULL IN (...)` alone would let it through
- `CHECK (ends_on IS NULL OR ends_on >= starts_on)`
- `CHECK (point_id IS NULL OR equipment_id IS NULL)`
- **A change of a `recurring` amount from a date is a new row**, the old one closed the day before.
  Editing in place is for a mistake only: it moves every month the row has reached
- A month's figure is the `one_off` rows dated in it plus, for each `recurring` row, `amount /
  period_months × days of the row in the month / days of the month`

## `equipment`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `name` | `VARCHAR(100) NOT NULL` | |
| `bought_on` | `DATE NOT NULL` | The write-off starts here |
| `price` | `NUMERIC(12,2) NOT NULL` | |
| `useful_life_months` | `SMALLINT NOT NULL CHECK (useful_life_months > 0)` | |
| `out_of_use_on` | `DATE` | Null while in use |
| `sale_price` | `NUMERIC(12,2)` | Null unless sold |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `CHECK (out_of_use_on IS NULL OR out_of_use_on >= bought_on)`
- `CHECK (sale_price IS NULL OR out_of_use_on IS NOT NULL)`
- **The write-off is not stored**: it follows from the row and is calculated when the report is read

### `equipment_points`

Where an item stood, and when.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `equipment_id` | `UUID NOT NULL REFERENCES equipment(id)` | |
| `point_id` | `UUID REFERENCES points(id)` | Null means shared |
| `starts_on` | `DATE NOT NULL` | The first is `bought_on` |
| `ends_on` | `DATE` | Null for the current place |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

Periods of one item never overlap and leave no gap; a move closes the current row the day before. A
mistake is corrected in place. The last row stays open when the item goes out of use: it still says
where its costs are charged. A cost with `equipment_id` has `starts_on >= bought_on`.

## `acquiring_rates`

**Replaced by one percentage of the organisation in force from a month**, see [the card fee](point-economics.md#the-card-fee). Decided 2026-12-31. This table
is not built; what follows is the former design.

Not built before selling. The cost of selling, which is calculated rather than entered — see
[costs](costs.md#the-cost-of-selling-is-calculated-not-entered).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | It is a bank contract, not a local decision |
| `payment_method` | `VARCHAR(20) NOT NULL` | Matching the method of [order_transactions](../selling/order-transactions.md) |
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
