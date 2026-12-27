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
| `kind` | `VARCHAR(10) NOT NULL` | `external`, `internal` |
| `price` | `NUMERIC(10,2)` | Per kilogram, litre or piece; null — no price from this day |
| `starts_on` | `DATE NOT NULL` | In force from this day until the next row's |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (product_id, point_id, kind, starts_on)`
- `CHECK (price >= 0)`
- `external` needs `is_sold`; `internal` needs `is_stored`, and a recipe to be set. When the card loses the mark, the
  price in force [ends that day](product.md#changing-a-card); when it loses the recipe, the price stays and may be ended by hand
- A kitchen selling croissants at the window and shipping them to a shop holds
  a row of each kind

A price for businesses is a third kind, added with selling to them.

## A change is a new row

**A price is never edited: a change adds a row from the day it is made**, and the earlier rows stay. The
price in force on a day is the row with the latest `starts_on` not after it. A second change on the same
day corrects that day's row. Decided 2026-12-27; it replaces a current value without history.

What was already charged or made does not read this table again: a line of an order keeps its price, and a
batch keeps the figures it was made at.

## Adding a product to a point is giving it a price

There is no separate "sold here" flag. The external row in force is the availability; a row with no price
withdraws something seasonal without losing what it used to cost. See
[products](products.md#what-makes-a-product-sellable-at-a-point).
