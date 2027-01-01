---
title: requests, request_lines, shipments, shipment_lines
type: reference
tags: [crew_system, operations, entity, transfers, requests, shipments]
sources: []
related: [_index.md, requests.md, shipment-and-receipt.md, ../stock/stock-movements.md, ../points/points.md, ../catalog/products.md, ../schema.md, ../supply/restocks.md, ../selling/order-transactions.md]
updated: 2027-01-01
stable: false
---

# requests, request_lines, shipments, shipment_lines

## `requests`

Goods asked for. See [requests](requests.md).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | The point that is asked |
| `customer` | `VARCHAR(10) NOT NULL` | `point`, `guest` |
| `customer_point_id` | `UUID REFERENCES points(id)` | Set only for `point`; same organisation, not the asked point |
| `guest_name` | `VARCHAR(100)` | Set only for `guest`, with the three below |
| `guest_phone` | `VARCHAR(30)` | |
| `guest_address` | `VARCHAR(300)` | |
| `delivery_price` | `NUMERIC(10,2)` | |
| `payment_method` | `VARCHAR(20)` | Of a `guest`, when paid before it was accepted; null otherwise |
| `paid_on` | `DATE` | Set with `payment_method`: the asked point's day. Both become the [payment](../selling/order-transactions.md) of its order when that is written |
| `needed_on` | `DATE NOT NULL` | The asked point's day |
| `comment` | `VARCHAR(500)` | |
| `status` | `VARCHAR(12) NOT NULL` | `new`, `accepted`, `declined`, `cancelled`. How far an accepted one has got is read from its order and shipment |
| `decline_reason` | `VARCHAR(300)` | |
| `created_by` | `UUID NOT NULL REFERENCES users(id)` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- One made from a [restock request](../supply/restocks.md#restock_lines) is found by `restock_lines.request_id`
- An accepted request has its [order](../selling/orders.md#orders), found by `orders.request_id`

## `request_lines`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `request_id` | `UUID NOT NULL REFERENCES requests(id)` | |
| `product_id` | `UUID NOT NULL REFERENCES products(id)` | Must be `is_stored` |
| `quantity` | `NUMERIC(14,4) NOT NULL` | In the base unit |
| `unit_price` | `NUMERIC(10,2)` | A guest's only: the external price when the line was added |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (request_id, product_id)`, `CHECK (quantity > 0)`

## `shipments`

The road of a completed order of the type `shipment`. To whom, the guest's data, the day needed and the payment are on the
[order](../selling/orders.md#orders). See [shipments](shipment-and-receipt.md).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | The sender |
| `order_id` | `UUID NOT NULL REFERENCES orders(id)` | A completed order of the type `shipment` of this point |
| `status` | `VARCHAR(12) NOT NULL` | `ready`, `on_the_way`, `received`, `cancelled`, `not_accepted` — the last a guest's only, from `on_the_way` |
| `dispatched_at` | `TIMESTAMPTZ` | |
| `received_on` | `DATE` | The receiver's day, on which the goods enter its stock; for a guest the sender's |
| `received_by` | `UUID REFERENCES users(id)` | |
| `created_by` | `UUID NOT NULL REFERENCES users(id)` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- One live shipment of an order: `UNIQUE (order_id) WHERE status NOT IN ('cancelled', 'not_accepted')`

## `shipment_lines`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `shipment_id` | `UUID NOT NULL REFERENCES shipments(id)` | |
| `product_id` | `UUID NOT NULL REFERENCES products(id)` | Must be `is_stored` |
| `quantity` | `NUMERIC(14,4) NOT NULL` | What is sent: the order's |
| `accepted_quantity` | `NUMERIC(14,4)` | Null until received. Never above `quantity`; for a guest equal to it |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (shipment_id, product_id)`, `CHECK (quantity > 0)`
- **No price**: what the goods are worth is on the [order's lines](../selling/orders.md#order_lines), what they cost on their
  [movements](../stock/stock-movements.md)
