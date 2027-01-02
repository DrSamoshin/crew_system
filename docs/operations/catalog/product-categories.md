---
title: product_categories
type: reference
tags: [crew_system, operations, entity, catalog, categories]
sources: []
related: [_index.md, product-fields.md, product.md, products.md, ../organisation/organisations.md, ../schema.md, ../economics/costs.md, ../stock/inventories.md]
updated: 2027-01-02
stable: false
---

# product_categories

A flat list per organisation — milk, coffee, cups. See
[product](product.md#categories).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `name` | `VARCHAR(100) NOT NULL` | Unique on `(org_id, LOWER(name))` |
| `is_active` | `BOOLEAN NOT NULL DEFAULT true` | False — hidden |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- **It may give its products fields** — see [product-fields](product-fields.md). Added 2026-12-31
- **Flat.** No parent, no tree. A category is a filter, and a filter with levels is a structure
- **As categories of [costs](../economics/costs.md#categories) work**: a new organisation has none, a
  name is shown as entered, one with cards is hidden and not deleted, an empty one is deleted
- **[Deleted cards](product.md#deleting-a-card) do not count.** With the category deleted, they are left without one, in the same write; a
  guest's order holds the name of the category of its own, and what reads the category from such a card shows none. Decided 2027-01-02
- **Its past counts keep its name** — see [inventories](../stock/inventories.md#inventories). While a count of it is open at any point it is not deleted, and the refusal names the
  count: the point and the day. Decided 2027-01-02
