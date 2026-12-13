---
title: products
type: reference
tags: [crew_system, operations, entity, catalog, products, units]
sources: []
related: [_index.md, product.md, units.md, product-categories.md, recipe-lines.md, product-point-prices.md, ../stock/balances.md, ../schema.md, ../_todo.md, ../stock/stock-balances.md]
updated: 2026-09-20
stable: false
---

# products

One table for everything a business handles — flour, milk, a cup, a croissant, a cappuccino. What
separates them is what they are allowed to do, not what kind they are. See
[product](product.md).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `category_id` | `UUID NOT NULL REFERENCES product_categories(id)` | Same organisation |
| `name` | `VARCHAR(100) NOT NULL` | Unique on `(org_id, LOWER(name))` |
| `base_unit` | `VARCHAR(8) NOT NULL` | `g`, `kg`, `ml`, `l`, `pcs` |
| `is_stored` | `BOOLEAN NOT NULL DEFAULT false` | Has a balance; may be an input or shipped |
| `is_sold` | `BOOLEAN NOT NULL DEFAULT false` | Has a price; may go into an order |
| `is_active` | `BOOLEAN NOT NULL DEFAULT true` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

## Rules

- `CHECK (is_stored OR is_sold)` — a row that is neither is meaningless and is refused
- **Deactivated, never deleted.** Order lines, recipes and movements reference it forever
- A balance exists only for `is_stored` — see [balances](../stock/balances.md)

## Units are constants, not a table

`base_unit` holds a string from a fixed set the code owns, with its family:

| Family | Units |
|---|---|
| Weight | `g`, `kg` |
| Volume | `ml`, `l` |
| Count | `pcs` |

The same reasoning as rights: the set is fixed, conversion inside a family is arithmetic, and a
table would be a copy of something the code already knows. The family exists so a recipe measuring
milk in grams against a balance held in litres is refused when saved — see [units](units.md).

## What makes a product sellable at a point

Three things together, and no single flag:

1. `is_sold` on the product
2. the point holds the matching capability — see [capabilities](../points/capabilities.md)
3. a [price](product-point-prices.md) exists for that point and that channel

The third is what a business actually manages day to day: adding a product to a point means giving
it a price there.
