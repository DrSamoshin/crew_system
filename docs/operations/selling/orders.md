---
title: orders, order_lines, order_attach_codes
type: reference
tags: [crew_system, operations, entity, selling, orders, refunds]
sources: []
related: [../points/capabilities.md, _index.md, order.md, statuses.md, refunds.md, ../catalog/product-point-prices.md, ../stock/stock-movements.md, ../customers/identification.md, ../points/points.md, ../schema.md, ../_todo.md, ../access/users.md, ../customers/loyalty-programmes.md, ../discounts/discounts.md, ../transfers/_index.md, ../economics/costs-tables.md]
updated: 2026-12-27
stable: false
---

# orders, order_lines, order_attach_codes

## `orders`

One document for everything that is made: for a guest and into stock — see [order](order.md). With the first
release of stock only `to_stock` is written; the columns of a guest's order come with guests' orders.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | Where it is made |
| `number` | `INTEGER NOT NULL` | Restarts each day at each point |
| `occurred_on` | `DATE NOT NULL` | The point's business day |
| `type` | `VARCHAR(10) NOT NULL` | `on_site`, `takeaway`, `to_stock` |
| `customer` | `VARCHAR(10) NOT NULL` | `guest`, `point` — `point` exactly for `to_stock`, and it is the point itself |
| `customer_id` | `UUID REFERENCES users(id)` | A guest who attached themselves |
| `request_id` | `UUID REFERENCES requests(id)` | An [order for a request](order.md#an-order-for-a-request); null for any other. One that is not cancelled per request |
| `status` | `VARCHAR(12) NOT NULL` | `open`, `assembled`, `completed`, `cancelled` — see [statuses](statuses.md) |
| `payment_method` | `VARCHAR(20)` | One per order. Null for `to_stock` |
| `total` | `NUMERIC(10,2)` | The sum of rounded lines, as placed. Null for `to_stock` |
| `created_by` | `UUID REFERENCES users(id)` | Null when a device did it |
| `completed_at` | `TIMESTAMPTZ` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (point_id, occurred_on, number)`, and the number is taken **inside the insert** —
  `INSERT ... SELECT coalesce(max(number),0)+1 ... RETURNING` — because two devices at one point
  must not receive the same one
- The type must be among the point's [order types](../points/capabilities.md) when the order is opened

## `order_lines`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `order_id` | `UUID NOT NULL REFERENCES orders(id)` | |
| `position` | `INTEGER NOT NULL` | The order lines are worked through in |
| `product_id` | `UUID NOT NULL REFERENCES products(id)` | |
| `quantity` | `NUMERIC(14,4) NOT NULL` | In the product's base unit. To stock: what was planned |
| `from_stock` | `NUMERIC(14,4)` | Of an order for a request: how much of `quantity` is taken from stock and reserved; the rest is to make |
| `made_quantity` | `NUMERIC(14,4)` | To stock only: what was made, set at completion. May be zero |
| `name` | `VARCHAR(100)` | Snapshot. A guest's only, with everything below |
| `category_name` | `VARCHAR(100)` | Snapshot |
| `unit_price` | `NUMERIC(10,2)` | Snapshot |
| `discount_id` | `UUID REFERENCES discounts(id)` | |
| `discount_amount` | `NUMERIC(10,2)` | The money taken off |
| `total` | `NUMERIC(10,2)` | |
| `is_refund` | `BOOLEAN NOT NULL DEFAULT false` | |
| `original_line_id` | `UUID REFERENCES order_lines(id)` | Set on a refund row |
| `returned_to_stock` | `BOOLEAN` | Only on a refund row, only for a stored product |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

**No cost.** It is on the movements the order caused — see
[stock_movements](../stock/stock-movements.md#a-movement-knows-its-amount).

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
