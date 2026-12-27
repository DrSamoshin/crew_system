---
title: product_point_prices
type: reference
tags: [crew_system, operations, entity, catalog, pricing, channels]
sources: []
related: [_index.md, pricing.md, products.md, ../points/points.md, ../selling/order.md, ../schema.md, ../selling/orders.md]
updated: 2026-12-27
stable: false
---

# product_point_prices

What a product is priced at, at a point. See [pricing](pricing.md).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `product_id` | `UUID NOT NULL REFERENCES products(id)` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | Same organisation as the product |
| `kind` | `VARCHAR(10) NOT NULL` | `sale`, `production` |
| `price` | `NUMERIC(10,2) NOT NULL` | Per kilogram, litre or piece |
| `is_active` | `BOOLEAN NOT NULL DEFAULT true` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (product_id, point_id, kind)`
- `CHECK (price >= 0)`
- `sale` needs `is_sold`; `production` needs `is_stored` and a recipe
- A kitchen selling croissants at the window and shipping them to a shop holds two rows

A price for businesses is a third kind, added with selling to them.

## No history, because what used it keeps it

The price is a current value and carries no period. A change takes effect from the moment it is made.
What was charged before is on the lines that charged it, and what goods were made at is on their batch.

This is the one place the standing "a value that is both fixed and revised is a row with a period"
convention does not apply, and deliberately: the history it would keep already exists somewhere that
cannot drift from it.

## Adding a product to a point is giving it a price

There is no separate "sold here" flag. The sale row is the availability — with `is_active` to withdraw
something seasonal without losing what it used to cost. See
[products](products.md#what-makes-a-product-sellable-at-a-point).
