---
title: productions
type: reference
tags: [crew_system, operations, entity, stock, production, recipes]
sources: []
related: [_index.md, movements.md, stock-movements.md, ../catalog/recipes.md, ../catalog/recipe-lines.md, ../points/points.md, ../schema.md]
updated: 2026-09-20
stable: false
---

# productions

A point turning products into a product by recipe: baking, roasting, grinding, packing. See
[recipes](../catalog/recipes.md).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | Must hold the `produces` capability |
| `product_id` | `UUID NOT NULL REFERENCES products(id)` | The output. Must be `is_stored` |
| `quantity` | `NUMERIC(14,4) NOT NULL` | How many were made |
| `occurred_on` | `DATE NOT NULL` | The point's business day |
| `person_id` | `UUID REFERENCES people(id)` | Null when a tablet did it |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

- `CHECK (quantity > 0)`
- The output must have [recipe lines](../catalog/recipe-lines.md); a product with none cannot be
  produced

## It writes the movements, and holds no lines of its own

One `production_out` per recipe line, at `line.quantity × production.quantity`, and one
`production_in` for the output at the material cost of everything consumed — see
[movements](movements.md#production-carries-materials-only).

There is no `production_lines` table: what was consumed is the recipe at the time, and the
movements record what actually left. Copying the lines into a third place would be a snapshot that
the movements already are.

## Only for a product that is stored

A cappuccino is never produced as a document, because it has no balance: selling it runs its recipe
at that moment. The two cases are the same recipe read by different events, and which one applies
falls out of the flags — see [product](../catalog/product.md#what-the-flags-decide).
