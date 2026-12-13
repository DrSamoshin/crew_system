---
title: recipe_lines
type: reference
tags: [crew_system, operations, entity, catalog, recipes]
sources: []
related: [_index.md, recipes.md, products.md, units.md, ../stock/movements.md, ../schema.md, ../_todo.md, ../stock/productions.md]
updated: 2026-09-20
stable: false
---

# recipe_lines

What one unit of a product is made of. See [recipes](recipes.md).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `product_id` | `UUID NOT NULL REFERENCES products(id)` | **The output** |
| `input_product_id` | `UUID NOT NULL REFERENCES products(id)` | Must be `is_stored` |
| `quantity` | `NUMERIC(14,4) NOT NULL` | In the **input's** base unit, per one unit of output |
| `display_unit` | `VARCHAR(8) NOT NULL` | What it was entered in, for reading it back |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (product_id, input_product_id)`
- `CHECK (quantity > 0)`, `CHECK (product_id <> input_product_id)`
- `display_unit` must belong to the same family as the input's `base_unit`

## There is no `recipes` table

A recipe is the set of lines pointing at their output, and nothing else. The catalogue is defined
once per organisation, so a product has one way of being made; a header row would carry a name
nobody reads and an identifier nothing needs.

A product with no lines simply has no recipe — which is exactly right for flour, and for a bottle of
cola that is bought and resold.

## Quantity is per one unit of output

A croissant takes 50 g of flour; baking two hundred multiplies. Recipes stated per batch — a dough
that yields forty — are not modelled, and would need a yield on a header that does not exist.
Recorded in [_todo.md](../_todo.md).

## Why a display unit is stored

Arithmetic uses the base unit, always. But a recipe is written once and read constantly, and
`0.0180 kg` is not how anybody thinks about a shot of coffee. The line keeps what it was entered in
so it can be shown back as `18 g`.

The cost is two columns that could disagree if something wrote one without the other. They are
written together and `display_unit` never takes part in a calculation.
