---
title: orders, order_lines, order_attach_codes
type: reference
tags: [crew_system, operations, entity, selling, orders, refunds]
sources: []
related: [_index.md, order.md, statuses.md, refunds.md, ../catalog/product-point-prices.md, ../stock/stock-movements.md, ../customers/identification.md, ../points/points.md, ../schema.md, ../_todo.md, ../access/users.md, ../customers/loyalty-programmes.md, ../discounts/discounts.md, ../transfers/_index.md, ../economics/costs-tables.md]
updated: 2026-12-07
stable: false
---

# orders, order_lines, order_attach_codes

## `orders`

One document for a guest, a business and another point alike — see [order](order.md).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | The seller |
| `number` | `INTEGER NOT NULL` | Restarts each day at each point |
| `occurred_on` | `DATE NOT NULL` | The point's business day |
| `counterparty` | `VARCHAR(10) NOT NULL` | `guest`, `business`, `point` |
| `counterparty_point_id` | `UUID REFERENCES points(id)` | Set only for `point` |
| `customer_id` | `UUID REFERENCES users(id)` | A guest who attached themselves |
| `status` | `VARCHAR(12) NOT NULL` | Below |
| `dispatched_at` | `TIMESTAMPTZ` | Set when the goods leave |
| `payment_method` | `VARCHAR(20)` | One per order. Null for `point` |
| `total` | `NUMERIC(10,2) NOT NULL` | The sum of rounded lines, as placed |
| `completed_at` | `TIMESTAMPTZ` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (point_id, occurred_on, number)`, and the number is taken **inside the insert** —
  `INSERT ... SELECT coalesce(max(number),0)+1 ... RETURNING` — because two tablets at one point
  must not receive the same one
- `CHECK` that `counterparty_point_id` is set exactly when `counterparty = 'point'`, and that
  `payment_method` is null in that case

### Five statuses, and one terminal name

`open`, `assembled`, `dispatched`, `completed`, `cancelled`. Forward only — see
[statuses](statuses.md).

What completion *is* differs by counterparty — a cup handed over, a delivery signed for, a receipt
confirmed at another point — but it is one state, because nothing in the system treats those three
differently once they have happened. Splitting `received` from `delivered` would be two names for
one row.

**Cancellation is only legal from `open`**, and returns whatever the order deducted; after assembly
the goods exist and undoing it is a [refund](refunds.md).

## `order_lines`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `order_id` | `UUID NOT NULL REFERENCES orders(id)` | |
| `product_id` | `UUID NOT NULL REFERENCES products(id)` | |
| `name` | `VARCHAR(100) NOT NULL` | Snapshot |
| `category_name` | `VARCHAR(100) NOT NULL` | Snapshot |
| `unit_price` | `NUMERIC(10,2) NOT NULL` | Snapshot |
| `quantity` | `NUMERIC(14,4) NOT NULL` | In the product's base unit. For an internal order, **what was accepted** |
| `dispatched_quantity` | `NUMERIC(14,4)` | Internal orders only: what left the shipper |
| `discount_id` | `UUID REFERENCES discounts(id)` | |
| `discount_amount` | `NUMERIC(10,2) NOT NULL DEFAULT 0` | The money taken off |
| `total` | `NUMERIC(10,2) NOT NULL` | |
| `is_refund` | `BOOLEAN NOT NULL DEFAULT false` | |
| `original_line_id` | `UUID REFERENCES order_lines(id)` | Set on a refund row |
| `returned_to_stock` | `BOOLEAN` | Only on a refund row, only for a stored product |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

**No cost.** Material cost is calculated at the month close by walking that month's movements — see
[month-close](../economics/month-close.md#the-close-is-where-cost-is-calculated).

### Rounding happens once, per line

```
total = round(unit_price * quantity - discount_amount, 2)   half up
```

and an order's total is the sum of rounded lines, never the rounding of a sum.

### A refund is a row, not an edit

It copies the name, price and discount from the original and points back at it. The refundable
quantity is the original minus what has already been returned. The original is never touched, which
is why an order has two totals — the stored one, and the one a response recomputes from what
survives — see [refunds](refunds.md#two-totals-both-correct).

`returned_to_stock` is null unless the row is a refund of a stored product; there is nothing to
return for a cappuccino.

### An internal order carries both quantities

Twenty croissants leave a kitchen and nineteen arrive. `dispatched_quantity` keeps what was sent and
`quantity` becomes what was accepted, so the shortage is a subtraction rather than a number nobody
recorded — which is what the discrepancy report is read from, see
[shipment-and-receipt](../transfers/shipment-and-receipt.md#no-dispute-procedure).

The sale is for what was accepted. The difference stays on the shipper's balance, because stock
moves at the receipt and only for the accepted quantity.

## `order_attach_codes`

What the till shows a guest to scan — see
[identification](../customers/identification.md#the-counter-shows-a-link-and-the-guest-scans-it).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `order_id` | `UUID NOT NULL REFERENCES orders(id)` | |
| `code_hash` | `VARCHAR(64) NOT NULL` | |
| `expires_at` | `TIMESTAMPTZ NOT NULL` | |
| `used_at` | `TIMESTAMPTZ` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

Single use and short-lived, or a photographed screen takes the order.

This is the **third table of this shape** — a code with an expiry and one use, beside a tablet's
connection code and a membership invitation. They stay three tables rather than one with a kind and
a polymorphic target, which would trade referential integrity for a saving of two small tables.
