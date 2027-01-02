---
title: products
type: reference
tags: [crew_system, operations, entity, catalog, products, units]
sources: []
related: [product-fields.md, _index.md, product.md, units.md, product-categories.md, recipe-lines.md, product-point-prices.md, ../stock/balances.md, ../schema.md, ../_todo.md, ../stock/stock-balances.md, ../transfers/shipments.md, ../stock/conversion.md, consumables.md]
updated: 2027-01-02
stable: false
---

# products

One table for everything a business handles — flour, milk, a cup, a croissant, a cappuccino. See
[product](product.md).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `category_id` | `UUID REFERENCES product_categories(id)` | Same organisation. Null only on a deleted card whose category was deleted after it |
| `name` | `VARCHAR(100) NOT NULL` | Unique on `(org_id, LOWER(name))` among the cards not deleted |
| `base_unit` | `VARCHAR(8) NOT NULL` | `g`, `ml`, `pcs` |
| `is_stored` | `BOOLEAN NOT NULL DEFAULT false` | "Ingredient": has a balance, may be an input or shipped |
| `is_sold` | `BOOLEAN NOT NULL DEFAULT false` | "Product": may have an external price and be sold |
| `is_consumable` | `BOOLEAN NOT NULL DEFAULT false` | "Consumable": has a balance, goes with orders by their type |
| `recipe_yield` | `NUMERIC(14,4)` | How much the recipe makes, in the base unit; null without a recipe |
| `recipe_minutes` | `NUMERIC(8,2)` | Minutes from start to end for the whole `recipe_yield`; null — not said |
| `content_quantity` | `NUMERIC(14,4)` | What is inside one piece, in `content_unit`; null — not said |
| `content_unit` | `VARCHAR(8)` | `g`, `ml` or `pcs`; set exactly when `content_quantity` is |
| `is_active` | `BOOLEAN NOT NULL DEFAULT true` | False — hidden |
| `deleted_at` | `TIMESTAMPTZ` | Null while the card exists; set on a used card that was [deleted](product.md#deleting-a-card) |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

## Rules

- `CHECK (is_stored OR is_sold OR is_consumable)`, `CHECK (NOT (is_consumable AND (is_stored OR is_sold)))`, `CHECK (recipe_yield > 0)`, `CHECK (recipe_minutes >= 0)`
- `CHECK (content_quantity > 0)`, `CHECK ((content_quantity IS NULL) = (content_unit IS NULL))`; both only on a card in
  `pcs` — see [units](units.md#what-is-inside-a-pack)
- `recipe_minutes` only with a recipe; what it is for is in [pricing](pricing.md#the-production-price-goes-by-the-time-of-making)
- `recipe_yield` is set exactly when the product has [recipe lines](recipe-lines.md)
- `CHECK (category_id IS NOT NULL OR deleted_at IS NOT NULL)`
- **A deleted card is read only by the history**: no list, search, choice or count of cards sees it — see [product](product.md#deleting-a-card)
- A consumable has no recipe and stands in no [recipe line](recipe-lines.md)
- A balance exists only for `is_stored` or `is_consumable` — see [balances](../stock/balances.md)

## Units are constants, not a table

`base_unit` is one of three strings the code owns: `g`, `ml`, `pcs`. Kilograms and litres are units of
entry and display — see [units](units.md). The set is fixed and the conversion is arithmetic, so a
table would be a copy of something the code already knows.

## What makes a product sellable at a point

Two things together, and no single flag:

1. `is_sold` on the product
2. an [external price](product-point-prices.md) at that point

How it is sold there — on site, takeaway, delivered — is the point's, see
[order types](../points/capabilities.md).
