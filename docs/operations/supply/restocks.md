---
title: stock_limits, restocks, restock_lines
type: reference
tags: [crew_system, operations, entity, supply, limits, restocking]
sources: []
related: [_index.md, restocking.md, ../stock/stock-movements.md, ../transfers/shipments.md, ../catalog/products.md, ../points/points.md, ../schema.md]
updated: 2027-01-02
stable: false
---

# stock_limits, restocks, restock_lines

See [restocking](restocking.md).

## `stock_limits`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | |
| `product_id` | `UUID NOT NULL REFERENCES products(id)` | Must be `is_stored`; same organisation |
| `minimum` | `NUMERIC(14,4) NOT NULL` | In the base unit. Below it the product is low |
| `up_to` | `NUMERIC(14,4) NOT NULL` | In the base unit |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (point_id, product_id)`, `CHECK (minimum > 0)`, `CHECK (up_to > minimum)`
- No limits — no row. A change is in the audit log and has no history of its own: what was asked keeps its quantity

## `restocks`

What a point asked for at once.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | The point that needs it |
| `comment` | `VARCHAR(500)` | |
| `created_by` | `UUID NOT NULL REFERENCES users(id)` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- It has no status: it is open for new lines while every line not withdrawn is `waiting` and there is one

## `restock_lines`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `restock_id` | `UUID NOT NULL REFERENCES restocks(id)` | |
| `product_id` | `UUID NOT NULL REFERENCES products(id)` | Must be `is_stored` |
| `quantity` | `NUMERIC(14,4) NOT NULL` | What was asked, in the base unit |
| `status` | `VARCHAR(12) NOT NULL` | `waiting`, `requested`, `ordered`, `received`, `declined`, `withdrawn` |
| `decided_quantity` | `NUMERIC(14,4)` | What was requested or ordered; null while waiting |
| `request_id` | `UUID REFERENCES requests(id)` | Set exactly when `requested`, and kept when received by it |
| `reason` | `VARCHAR(300)` | Why it was declined, or why the request came back |
| `decided_by` | `UUID REFERENCES users(id)` | |
| `decided_at` | `TIMESTAMPTZ` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `CHECK (quantity > 0)`, `CHECK (decided_quantity > 0)`
- Asking adds no second waiting line of a product at a point: it changes the one there, the latest when there are two. Checked by the
  API under the lock of the point's requests. Two appear only when a line comes back from a request that was
  [declined or cancelled](restocking.md#deciding), or whose order was refunded whole without having been received: then `request_id` and
  `decided_quantity` are emptied and `reason` says it
- **How much came by an ordered line** is read from the supplies that carry its id — see
  [stock_movements](../stock/stock-movements.md) — less the cancelled ones
