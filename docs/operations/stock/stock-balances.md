---
title: stock_balances
type: reference
tags: [crew_system, operations, entity, stock, batches, fifo, concurrency]
sources: []
related: [_index.md, balances.md, stock-movements.md, ../catalog/products.md, ../points/points.md, ../supply/supply.md, ../schema.md, ../_todo.md, ../catalog/units.md, ../economics/costs.md, ../economics/point-economics.md]
updated: 2027-01-01
stable: false
---

# stock_balances

A batch: what is at a point, of one product, at one price. See [balances](balances.md).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | |
| `product_id` | `UUID NOT NULL REFERENCES products(id)` | Must be `is_stored` or `is_consumable` |
| `unit_price` | `NUMERIC(14,6) NOT NULL` | What a base unit cost. Part of the identity |
| `internal_price` | `NUMERIC(14,6)` | Per base unit; only for goods made at this point that has one. Part of the identity |
| `is_internal` | `BOOLEAN NOT NULL DEFAULT false` | Came from another point of the organisation at an internal price or at cost. Part of the identity |
| `made_price` | `NUMERIC(14,6)` | What a base unit really cost the point that made it; only of goods from an own point, or made or converted of them. Part of the identity |
| `unit_vat` | `NUMERIC(14,6) NOT NULL DEFAULT 0` | The [VAT](../economics/point-economics.md#vat) in `unit_price`; none in the price of goods from an own point. Part of the identity |
| `made_vat` | `NUMERIC(14,6) NOT NULL DEFAULT 0` | The VAT in `made_price`; 0 without one. Part of the identity |
| `quantity` | `NUMERIC(14,4) NOT NULL` | In the product's base unit. **May be negative** |
| `last_in_at` | `TIMESTAMPTZ NOT NULL` | When goods last came into it; the latest one holds the [last price](balances.md#the-last-price) |
| `created_at` | `TIMESTAMPTZ NOT NULL` | The FIFO order |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE NULLS NOT DISTINCT (point_id, product_id, unit_price, internal_price, is_internal, made_price, unit_vat, made_vat)` — a supply
  at an existing price with the same VAT tops that row up; with another rate it is a batch of its own
- A row consumed exactly or beyond by a deduction is **removed**, except the last one, which is
  allowed to go negative, and the one with the latest `last_in_at`, which stays at zero and is passed over by the walk
- No `CHECK (quantity >= 0)`: a negative balance is a working state, not a corruption
- **Six decimals in the price**, because it is the price of a gram: 8.49 for a kilogram is `0.008490`. Two
  decimals would turn it into `0.01`

## Deduction is one statement

Reading a quantity, deciding in the application and writing it back loses a sale whenever two
devices sell the same drink in the same second. The arithmetic belongs inside the statement:

```sql
UPDATE stock_balances SET quantity = quantity - $1, updated_at = now()
WHERE id = $2 RETURNING quantity
```

Taking ready goods into an open order locks the product's batches at the point for the same reason: two orders
must not reserve the same last box.

## The FIFO order is keyed on `created_at`

Batches are walked oldest first by when they were created. The legacy system uses `updated_at`, which sends
a topped-up batch to the back of the queue, so the stock that has been there longest is consumed last.
Decided 2026-12-27.

The ordering is approximate either way, because a batch is keyed by price and its VAT: two deliveries at one
price with one rate are one row, and which of them is being consumed is not a question the table can answer.
