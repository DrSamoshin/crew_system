---
title: loyalty_programmes, loyalty_entries, coupons
type: reference
tags: [crew_system, operations, entity, customers, loyalty, stamps, coupons]
sources: []
related: [_index.md, loyalty.md, identification.md, ../discounts/discounts.md, ../selling/orders.md, ../access/people.md, ../schema.md, ../_todo.md]
updated: 2026-09-20
stable: false
---

# loyalty_programmes, loyalty_entries, coupons

Stamps and coupons, both of them conditions on a [discount](../discounts/discounts.md) — see
[loyalty](loyalty.md).

## `loyalty_programmes`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `name` | `VARCHAR(100) NOT NULL` | |
| `category_id` | `UUID REFERENCES product_categories(id)` | What counts towards it |
| `product_id` | `UUID REFERENCES products(id)` | Or one product exactly |
| `required_count` | `INTEGER NOT NULL` | Six, for a seventh free |
| `reward_discount_id` | `UUID NOT NULL REFERENCES discounts(id)` | The entry applied when it completes |
| `is_active` | `BOOLEAN NOT NULL DEFAULT true` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `CHECK` exactly one of `category_id` and `product_id` is set
- `CHECK (required_count > 0)`

## `loyalty_entries`

Accumulation is a **ledger, not a counter**.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `person_id` | `UUID NOT NULL REFERENCES people(id)` | |
| `programme_id` | `UUID NOT NULL REFERENCES loyalty_programmes(id)` | |
| `order_id` | `UUID NOT NULL REFERENCES orders(id)` | What earned or spent it |
| `delta` | `INTEGER NOT NULL` | `+1` on a qualifying purchase, `−required_count` on a reward |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

A person's progress is the sum of their deltas for a programme. A stored counter would be a derived
fact that can drift from the orders behind it, and would also leave "why does it say four" with no
answer — the same reasoning that keeps a balance's history in
[stock_movements](../stock/stock-movements.md).

**Append-only.** A refunded purchase is another entry with `−1`, not a deletion.

## `coupons`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `discount_id` | `UUID NOT NULL REFERENCES discounts(id)` | |
| `code` | `VARCHAR(32) NOT NULL UNIQUE` | |
| `person_id` | `UUID REFERENCES people(id)` | Null means anybody holding it |
| `expires_at` | `TIMESTAMPTZ` | |
| `used_at` | `TIMESTAMPTZ` | |
| `used_order_id` | `UUID REFERENCES orders(id)` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

The **fourth table** of the code-with-an-expiry shape, and the first that may be bound to a person.
It stays its own table for the reason the others do — see [schema](../schema.md#conventions).

## There is no `customers` table

A customer is a [person](../access/people.md), and being a customer of a business is having bought
from it: `orders.customer_id` is the whole relationship. A row asserting it would be a second answer
to a question the orders already settle.
