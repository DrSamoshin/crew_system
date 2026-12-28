---
title: requests, request_lines, shipments, shipment_lines
type: reference
tags: [crew_system, operations, entity, transfers, requests, shipments]
sources: []
related: [_index.md, requests.md, shipment-and-receipt.md, ../stock/stock-movements.md, ../points/points.md, ../catalog/products.md, ../schema.md]
updated: 2026-12-27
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
| `guest_name` | `VARCHAR(100)` | Set only for `guest`, with the four below |
| `guest_phone` | `VARCHAR(30)` | |
| `guest_address` | `VARCHAR(300)` | |
| `delivery_price` | `NUMERIC(10,2)` | |
| `payment_method` | `VARCHAR(20)` | `cash`, `card`, `transfer`. Null until paid |
| `needed_on` | `DATE NOT NULL` | The asked point's day |
| `comment` | `VARCHAR(500)` | |
| `status` | `VARCHAR(12) NOT NULL` | `new`, `accepted`, `done`, `declined`, `cancelled`, `not_accepted` — the last a guest's only |
| `decline_reason` | `VARCHAR(300)` | |
| `created_by` | `UUID NOT NULL REFERENCES users(id)` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- A guest's request is not `accepted` or `done` with `payment_method` null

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

Goods leaving a stock. See [shipments](shipment-and-receipt.md).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | The sender |
| `request_id` | `UUID REFERENCES requests(id)` | Null when nobody asked |
| `customer` | `VARCHAR(10) NOT NULL` | `point`, `guest` |
| `customer_point_id` | `UUID REFERENCES points(id)` | Set only for `point` |
| `guest_name`, `guest_phone`, `guest_address`, `delivery_price`, `payment_method` | as in `requests` | Set only for `guest`; copied from the request when there is one |
| `comment` | `VARCHAR(500)` | |
| `status` | `VARCHAR(12) NOT NULL` | `ready`, `on_the_way`, `received`, `cancelled`, `not_accepted` — the last a guest's only, from `on_the_way` |
| `dispatched_at` | `TIMESTAMPTZ` | |
| `received_on` | `DATE` | The sender's day, on which its movements and its income stand |
| `received_by` | `UUID REFERENCES users(id)` | |
| `created_by` | `UUID NOT NULL REFERENCES users(id)` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- One shipment of a request that is not cancelled: `UNIQUE (request_id) WHERE status <> 'cancelled'`
- A guest's shipment is not `on_the_way` or `received` with `payment_method` null
- The receiver's movements stand on the receiver's own day, which differs only across time zones

## `shipment_lines`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `shipment_id` | `UUID NOT NULL REFERENCES shipments(id)` | |
| `product_id` | `UUID NOT NULL REFERENCES products(id)` | Must be `is_stored` |
| `quantity` | `NUMERIC(14,4) NOT NULL` | What is sent |
| `accepted_quantity` | `NUMERIC(14,4)` | Null until received. Never above `quantity`; for a guest equal to it |
| `unit_price` | `NUMERIC(10,2)` | A guest's only: the external price |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (shipment_id, product_id)`, `CHECK (quantity > 0)`
- **The reserve is the lines of shipments that are `ready` or `on_the_way`**, summed by the sender and the
  product. No table holds it — see [balances](../stock/balances.md#on-hand-reserved-available)
- **A line between points carries no price**: what it was worth is on its two
  [movements](../stock/stock-movements.md)
- A guest's line is worth `unit_price × quantity`, the quantity in kilograms, litres or pieces, rounded half
  up to cents
