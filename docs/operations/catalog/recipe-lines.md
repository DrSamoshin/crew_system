---
title: recipe_lines
type: reference
tags: [crew_system, operations, entity, catalog, recipes]
sources: []
related: [_index.md, recipes.md, products.md, units.md, ../stock/movements.md, ../schema.md, ../_todo.md]
updated: 2026-12-27
stable: false
---

# recipe_lines

What a product is made of. See [recipes](recipes.md).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `product_id` | `UUID NOT NULL REFERENCES products(id)` | **The output** |
| `input_product_id` | `UUID NOT NULL REFERENCES products(id)` | Must be `is_stored` |
| `quantity` | `NUMERIC(14,4) NOT NULL` | In the **input's** base unit, for the whole `recipe_yield` of the output |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (product_id, input_product_id)`
- `CHECK (quantity > 0)`, `CHECK (product_id <> input_product_id)`
- A cycle through several recipes is refused on write
- What making `n` takes of an input: `quantity × n / recipe_yield`, rounded half up to four decimals once,
  for the whole of `n`

## There is no `recipes` table

A recipe is the set of lines pointing at their output, and how much they make is
[`products.recipe_yield`](products.md). The catalogue is defined once per organisation, so a product
has one way of being made; a header row would carry a name nobody reads.

A product with no lines simply has no recipe — which is exactly right for flour, and for a can of
cola that is bought and resold.
