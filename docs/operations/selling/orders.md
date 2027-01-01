---
title: orders, order_lines, order_attach_codes
type: reference
tags: [crew_system, operations, entity, selling, orders, refunds]
sources: []
related: [../points/capabilities.md, _index.md, order.md, statuses.md, refunds.md, ../catalog/product-point-prices.md, ../stock/stock-movements.md, ../customers/identification.md, ../points/points.md, ../schema.md, ../_todo.md, ../access/users.md, ../customers/loyalty-programmes.md, ../discounts/discounts.md, ../transfers/_index.md, ../economics/costs-tables.md, tags.md, ../../web/sales.md]
updated: 2027-01-01
stable: false
---

# orders, order_lines, order_attach_codes

## `orders`

One document for everything a point takes into work: for a guest, for another point and into stock — see [order](order.md). With
stock `to_stock` and `shipment` are written; `on_site` and `takeaway` come with sales.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | Where it is made |
| `number` | `INTEGER NOT NULL` | Restarts each day at each point |
| `occurred_on` | `DATE NOT NULL` | The point's business day it was opened on; of an order to stock, the day it is for |
| `type` | `VARCHAR(10) NOT NULL` | `on_site`, `takeaway`, `shipment`, `to_stock` |
| `customer` | `VARCHAR(10) NOT NULL` | `guest`, `point`. For `to_stock` it is `point`, the point itself |
| `customer_point_id` | `UUID REFERENCES points(id)` | Set exactly for `shipment` to a point; same organisation, not this point |
| `guest_name`, `guest_phone`, `guest_address` | `VARCHAR(100)`, `(30)`, `(300)` | Set exactly for `shipment` to a guest. Corrected until the shipment leaves |
| `delivery_price` | `NUMERIC(10,2)` | Of a `shipment` to a guest; may be zero |
| `delivery_refunded_on` | `DATE` | The day the delivery price was given back, whole; null if it was not |
| `needed_on` | `DATE` | The day it is needed, of a `shipment` |
| `comment` | `VARCHAR(500)` | |
| `customer_id` | `UUID REFERENCES users(id)` | A guest who attached themselves |
| `request_id` | `UUID REFERENCES requests(id)` | The [request](order.md#from-a-request-or-without-one) it came from; null for any other. One order that is not cancelled per request |
| `status` | `VARCHAR(12) NOT NULL` | `open`, `completed`, `cancelled` — see [statuses](statuses.md) |
| `payment_method` | `VARCHAR(20)` | `cash`, `card`, `transfer`. One per order, with the one exception below, set when a guest's order is written; always null for a `point` |
| `paid_on` | `DATE` | The point's day the guest paid: the day of the income. Set with `payment_method`. Of an order from a request paid earlier, the day of that payment |
| `added_total`, `added_payment_method`, `added_paid_on` | `NUMERIC(10,2)`, `VARCHAR(20)`, `DATE` | What was [added to a request paid before](order.md#payment), how and when it was paid; all three or none. `payment_method` and `paid_on` are then of the rest of `total` |
| `total` | `NUMERIC(10,2)` | The sum of rounded lines, with the delivery price. For another point set at completion, at the internal price. Null for `to_stock` |
| `created_by` | `UUID REFERENCES users(id)` | Null when a device did it |
| `completed_at` | `TIMESTAMPTZ` | |
| `completed_on` | `DATE` | The point's day its movements and its income stand on. Of an order to stock equal to `occurred_on` |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (point_id, occurred_on, number)`, and the number is taken **inside the insert** —
  `INSERT ... SELECT coalesce(max(number),0)+1 ... RETURNING` — because two devices at one point
  must not receive the same one
- The type must be among the point's [order types](../points/capabilities.md) when the order is opened
- A guest's order never has `payment_method` or `paid_on` null, and is never `cancelled`
- **The reserve is read from open orders**: `from_stock` of their lines, and by recipe the ingredients of `quantity − from_stock`. No
  table holds it — see [balances](../stock/balances.md#on-hand-reserved-available)

## `order_lines`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `order_id` | `UUID NOT NULL REFERENCES orders(id)` | |
| `position` | `INTEGER NOT NULL` | The order lines are worked through in |
| `product_id` | `UUID NOT NULL REFERENCES products(id)` | |
| `quantity` | `NUMERIC(14,4) NOT NULL` | In the product's base unit. To stock: what was planned |
| `from_stock` | `NUMERIC(14,4)` | How much of `quantity` is taken from stock; the rest is to make, or missing when the product has no recipe. Null for `to_stock`, which makes all of it |
| `made_quantity` | `NUMERIC(14,4)` | To stock only: what was made, set at completion. May be zero |
| `name` | `VARCHAR(100)` | Snapshot. A guest's only, with everything down to `discount_amount` |
| `category_name` | `VARCHAR(100)` | Snapshot |
| `unit_price` | `NUMERIC(10,2)` | Snapshot |
| `discount_id` | `UUID REFERENCES discounts(id)` | |
| `discount_name` | `VARCHAR(100)` | Snapshot |
| `discount_amount` | `NUMERIC(10,2)` | The money taken off |
| `total` | `NUMERIC(10,2)` | For another point: the internal price of the batches it took, set at completion |
| `is_refund` | `BOOLEAN NOT NULL DEFAULT false` | |
| `original_line_id` | `UUID REFERENCES order_lines(id)` | Set on a refund row |
| `returned_to_stock` | `BOOLEAN` | Only on a refund row, only for a stored product |
| `refunded_on` | `DATE` | Only on a refund row: the point's day it is dated |
| `refund_reason` | `VARCHAR(300)` | Only on a refund row, optional; the same on every row written together |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

**No cost.** It is on the movements the order caused — see
[stock_movements](../stock/stock-movements.md#a-movement-knows-its-amount).

### Rounding happens per line

```
discount_amount = round(unit_price * quantity * percent / 100, 2)   half up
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

## `order_tags`

The [tags](tags.md) an order carries: `order_id`, `tag_id`, unique together. A row is deleted when the tag is taken off.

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
