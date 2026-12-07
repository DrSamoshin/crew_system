---
title: product_categories
type: reference
tags: [crew_system, operations, entity, catalog, categories]
sources: []
related: [_index.md, product.md, products.md, ../organisation/organisations.md, ../schema.md]
updated: 2026-09-20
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
| `is_active` | `BOOLEAN NOT NULL DEFAULT true` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- **Flat.** No parent, no tree. A category is a filter, and a filter with levels is a structure
- Deactivated, never deleted: an order line snapshots a category name and the row stays behind it
