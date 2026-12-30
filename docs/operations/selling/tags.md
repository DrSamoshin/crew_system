---
title: Order Tags
type: page
tags: [crew_system, operations, selling, orders, tags]
sources: []
related: [_index.md, order.md, orders.md, ../discounts/directory.md, ../schema.md, ../../web/sales.md, ../../web/organisation.md]
updated: 2026-12-30
stable: false
---

# Order Tags

**A tag marks an order with anything the business wants to tell apart**: Instagram, staff, no sugar, regular guest. The system
gives them no meaning. Decided 2026-12-30.

- **They come from the organisation's list**, kept in the settings with `settings.edit`; nothing is typed at the till
- **An order of a guest carries any number of them**, chosen when it is written and changed at any time, on a completed order too,
  with `sales.edit`
- **They move nothing**: not a price, not a discount, not the stock
- **Orders are filtered by them**, with the sum of what is shown
- **A tag on any order is hidden, not deleted**: it is no longer offered and stays where it was put. An unused one is deleted.
  Renaming shows on past orders too

## `tags`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `name` | `VARCHAR(50) NOT NULL` | Unique on `(org_id, LOWER(name))` |
| `is_active` | `BOOLEAN NOT NULL DEFAULT true` | False — hidden |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

Which orders carry a tag is in [order_tags](orders.md#order_tags).
