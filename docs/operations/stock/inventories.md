---
title: inventories and inventory_lines
type: reference
tags: [crew_system, operations, entity, stock, inventory]
sources: []
related: [_index.md, inventory.md, stock-movements.md, ../catalog/product-categories.md, ../points/points.md, ../schema.md]
updated: 2027-01-02
stable: false
---

# inventories, inventory_lines

A count of a point's stock. See [inventory](inventory.md).

## `inventories`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | |
| `category_id` | `UUID REFERENCES product_categories(id)` | Null — the whole stock, or a deleted category when `category_name` is set |
| `category_name` | `VARCHAR(100)` | Null while the category exists; the name it had when it was [deleted](../catalog/product-categories.md) |
| `counted_on` | `DATE NOT NULL` | The point's day the count is for |
| `created_by` | `UUID NOT NULL REFERENCES users(id)` | |
| `applied_by` | `UUID REFERENCES users(id)` | |
| `applied_at` | `TIMESTAMPTZ` | Null while it is open |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- **A deleted category leaves its name on its counts**: `category_name` is written and `category_id` emptied in the write that deletes it, so a count of it is never
  read as one of the whole stock. `CHECK (category_id IS NULL OR category_name IS NULL)`, and an open count has no `category_name`. Decided 2027-01-02
- One open count per point: `UNIQUE (point_id) WHERE applied_at IS NULL`
- `counted_on` is not later than the point's today, and not before the last applied count of a product in
  it

## `inventory_lines`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `inventory_id` | `UUID NOT NULL REFERENCES inventories(id)` | |
| `product_id` | `UUID NOT NULL REFERENCES products(id)` | Must be `is_stored` |
| `counted` | `NUMERIC(14,4) NOT NULL` | What was found, in the base unit |
| `counted_at` | `TIMESTAMPTZ NOT NULL` | When the quantity was entered or last changed |
| `expected` | `NUMERIC(14,4)` | The balance less what was on the way, written when applied: at `counted_at` for a count of the same day, else at the end of `counted_on` |
| `unit_price` | `NUMERIC(14,6)` | Entered only for a product with no price at the point |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (inventory_id, product_id)`, `CHECK (counted >= 0)`
- A product with no line was not counted and is not touched
- **`expected` is calculated while the count is open** and kept once it is applied: it is what the
  difference was taken from
- The difference is the [movement](stock-movements.md) of type `inventory`, with `inventory_id`; a line that
  agrees writes none
