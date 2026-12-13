---
title: stock_movements
type: reference
tags: [crew_system, operations, entity, stock, movements, audit]
sources: []
related: [_index.md, movements.md, stock-balances.md, inventory.md, ../selling/order.md, ../economics/month-close.md, ../access/authentication.md, ../schema.md, ../selling/orders.md, ../transfers/_index.md, ../supply/_index.md, productions.md]
updated: 2026-12-07
stable: false
---

# stock_movements

Every change to a balance, and nothing changes a balance without one. See
[movements](movements.md).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | |
| `product_id` | `UUID NOT NULL REFERENCES products(id)` | |
| `type` | `VARCHAR(20) NOT NULL` | See below |
| `quantity` | `NUMERIC(14,4) NOT NULL` | Signed: positive in, negative out |
| `unit_price` | `NUMERIC(10,2)` | The effective price of what moved; null when nothing was costed |
| `user_id` | `UUID REFERENCES users(id)` | **Null when a device did it** |
| `order_id` | `UUID REFERENCES orders(id)` | |
| `production_id` | `UUID REFERENCES productions(id)` | |
| `occurred_on` | `DATE NOT NULL` | The point's day — see [points](../points/points.md) |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

Movements are **append-only**. A mistake is another movement, never an edit.

## Types

| `type` | Direction | Parent |
|---|---|---|
| `supply` | in | none — the movement is the document |
| `production_in` / `production_out` | in / out | `production_id` |
| `sale` | out | `order_id` |
| `transfer_in` / `transfer_out` | in / out | `order_id` — an internal shipment is an order |
| `write_off` | out | none |
| `inventory` | either | none |

**Three types have no parent**, and that is the point of them: a supply, a write-off and an
inventory adjustment are complete in themselves. There is no counting document — the difference a
count finds *is* the movement, see [inventory](inventory.md).

`orders` and `productions` are written with their own blocks; the columns are declared here because
the movement is where they meet. **There is no transfer table** and no third column: an internal
shipment is an order, so its movements at both points carry the same `order_id` — see
[transfers](../transfers/_index.md).

## A person only when a person did it

`user_id` is null for a sale, because a till is a device and nobody signs into it — **who took an
order does not matter**, see [authentication](../access/authentication.md).

It is set for anything that needed a signed-in person: an inventory adjustment, a change of a
batch's price, a supply. Those are exactly the actions held as rights beyond the device, so the
distinction costs nothing and gives the one trail there is.

## `unit_price` is the effective price, not a batch's

A deduction spanning two batches has a price that is neither of theirs: `cost / quantity`, rounded
half up to two places. Null means nothing was costed — a product at a point that has never had a
batch, which only happens before its first supply.

## Why the day is a column

`occurred_on` is the point's business day, resolved with the point's timezone when the movement is
written. Deriving it later from `created_at` would mean re-deciding it against whatever timezone the
point has today, and the month close reads it — see
[month-close](../economics/month-close.md).
