---
title: discounts, discount_rights
type: reference
tags: [crew_system, operations, entity, discounts, channels]
sources: []
related: [_index.md, directory.md, bearers.md, ../customers/loyalty-programmes.md, ../selling/orders.md, ../access/memberships.md, ../schema.md]
updated: 2026-12-30
stable: false
---

# discounts, discount_rights

The directory a till chooses from. Nothing is typed by hand — see
[directory](directory.md). With sales come `name`, `kind`, `value` and `is_active`; `channel`, `condition` and
`discount_rights` wait for businesses and loyalty programmes. Decided 2026-12-30.

## `discounts`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `name` | `VARCHAR(100) NOT NULL` | What a member of staff sees |
| `kind` | `VARCHAR(10) NOT NULL` | `percent` or `amount` |
| `value` | `NUMERIC(10,2) NOT NULL` | Per cent, or money |
| `channel` | `VARCHAR(10) NOT NULL` | `guest`, `business`, `internal` |
| `condition` | `VARCHAR(10) NOT NULL DEFAULT 'none'` | `none`, `stamps`, `coupon` |
| `is_active` | `BOOLEAN NOT NULL DEFAULT true` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `name` is unique on `(org_id, LOWER(name))`
- `CHECK (value > 0)` and, for `percent`, `CHECK (value <= 100)`
- **No bearer column.** The organisation carries every discount, because only an owner maintains the
  directory and every entry is therefore its decision — see [bearers](bearers.md)
- **The channel is the guard.** A `guest` order never offers an `internal` entry, which is why no
  right had to protect the internal price

## `discount_rights`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `discount_id` | `UUID NOT NULL REFERENCES discounts(id) ON DELETE CASCADE` | |
| `right` | `VARCHAR(64) NOT NULL` | A constant, as in [role_rights](../access/memberships.md) |

`UNIQUE (discount_id, right)`. Empty means anybody who may sell may apply it; a campaign only a
manager may grant names the right here rather than relying on who happens to be standing there.

## A condition points at a programme, and the programme points back

`condition = 'stamps'` or `'coupon'` says *that* an entry is conditional. What the condition
actually is lives with the programme that owns it — see
[loyalty_programmes](../customers/loyalty-programmes.md), which names this discount as its reward.

The reference runs that way round because one discount is the reward of one programme, and putting
a programme id here would leave it null on every ordinary entry.
