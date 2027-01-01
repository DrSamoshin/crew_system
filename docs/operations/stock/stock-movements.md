---
title: stock_movements
type: reference
tags: [crew_system, operations, entity, stock, movements, audit]
sources: []
related: [_index.md, movements.md, stock-balances.md, inventory.md, ../selling/order.md, ../economics/month-close.md, ../access/authentication.md, ../schema.md, ../selling/orders.md, ../transfers/_index.md, ../supply/_index.md, inventories.md, ../transfers/shipments.md, ../catalog/pricing.md, conversion.md, ../supply/restocking.md, ../supply/restocks.md, ../catalog/consumables.md, ../economics/costs.md, ../economics/point-economics.md]
updated: 2027-01-01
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
| `amount` | `NUMERIC(14,4) NOT NULL` | What the quantity cost, with the same sign |
| `internal_amount` | `NUMERIC(14,4) NOT NULL DEFAULT 0` | The part of `amount` taken from or put into batches that are `is_internal` |
| `made_amount` | `NUMERIC(14,4)` | What the quantity really cost, with the same sign, of goods from an own point, or made or converted of them; null where it is not known |
| `vat_amount` | `NUMERIC(14,4) NOT NULL DEFAULT 0` | The [VAT](../economics/point-economics.md#vat) in `amount`, with the same sign |
| `made_vat_amount` | `NUMERIC(14,4) NOT NULL DEFAULT 0` | The VAT in `made_amount`; 0 where that is null |
| `vat_rate` | `NUMERIC(5,2)` | The rate entered with a supply, a percentage from 0 to 100; 0 is no VAT, null a supply entered without a rate |
| `user_id` | `UUID REFERENCES users(id)` | **Null when a device did it** |
| `order_id` | `UUID REFERENCES orders(id)` | |
| `shipment_id` | `UUID REFERENCES shipments(id)` | |
| `inventory_id` | `UUID REFERENCES inventories(id)` | |
| `restock_line_id` | `UUID REFERENCES restock_lines(id)` | On a `supply` entered by [receiving](../supply/restocking.md#receiving-what-was-ordered) an ordered line |
| `converts_id` | `UUID UNIQUE REFERENCES stock_movements(id)` | On `converted_in`: the `converted_out` it came from, of the same point and day |
| `cancels_id` | `UUID UNIQUE REFERENCES stock_movements(id)` | The movement it cancels: of a supply, of an order to stock or of a conversion |
| `occurred_on` | `DATE NOT NULL` | The point's day — see [points](../points/points.md) |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

Movements are **append-only**. A mistake is another movement, never an edit.

## Types

| `type` | Direction | Document |
|---|---|---|
| `supply` | in | none — the movement is the document |
| `supply_cancelled` | out | `cancels_id` — with the quantity, the amount and the day of that supply |
| `made` / `used` | in / out | `order_id` — what an order makes: the product in, its ingredients out. Cancelled: the same types with the opposite sign and `cancels_id` |
| `converted_out` / `converted_in` | out / in | none — the pair is the document, joined by `converts_id`: a [conversion](conversion.md). Amounts are equal with opposite signs. Cancelled: the same types with the opposite sign and `cancels_id` |
| `sale` | out | `order_id` of a guest's order, a delivery included |
| `consumable` | out | `order_id` of any order: what it was packed and served with, see [consumables](../catalog/consumables.md) |
| `refund` | in | `order_id` — goods returned with a [refund](../selling/refunds.md) |
| `transfer_out` | out | `order_id` — at the sender, when an order for another point is completed |
| `transfer_in` | in | `shipment_id` — at the receiver, when it is accepted |
| `inventory` | either | `inventory_id` |
| `opening` | in | `inventory_id` — the first arrival of a product by a count |

## A movement knows its amount

A deduction spanning two batches has a cost that is neither batch's price times the quantity, so the
**sum** is kept, not a price. Everything that reports cost adds up these sums: nothing walks batches a
second time. Decided 2026-12-27; it replaces calculating the cost at the month close.

Four decimals, because half a gram of yeast costs less than a cent. A report rounds the sum of a line to
cents.

Changing a [batch's price](balances.md#changing-a-batchs-price) writes no movement: no quantity moved. It is
in the audit log.

## A person only when a person did it

`user_id` is null for a sale at a till: a till is a device and nobody signs into it — **who took an
order does not matter**, see [authentication](../access/authentication.md). It is set for everything done by
somebody signed in.

## Why the day is a column

`occurred_on` is the point's business day, resolved with the point's timezone when the movement is
written, or named by whoever enters a supply, an order to stock, a conversion or a count for an earlier day. Deriving it
later from `created_at` would mean re-deciding it against whatever timezone the point has today.
