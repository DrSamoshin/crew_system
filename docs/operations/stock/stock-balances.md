---
title: stock_balances
type: reference
tags: [crew_system, operations, entity, stock, batches, fifo, concurrency]
sources: []
related: [_index.md, balances.md, stock-movements.md, ../catalog/products.md, ../points/points.md, ../supply/supply.md, ../schema.md, ../_todo.md]
updated: 2026-09-20
stable: false
---

# stock_balances

A batch: what is at a point, of one product, at one price. See [balances](balances.md).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | |
| `product_id` | `UUID NOT NULL REFERENCES products(id)` | Must be `is_stored` |
| `unit_price` | `NUMERIC(10,2) NOT NULL` | Part of the identity |
| `quantity` | `NUMERIC(14,4) NOT NULL` | In the product's base unit. **May be negative** |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (point_id, product_id, unit_price)` — two batches of one product at one point never share
  a price, and a supply at an existing price tops that row up
- A row consumed exactly or beyond by a deduction is **removed**, except the last one, which is
  allowed to go negative
- No `CHECK (quantity >= 0)`: a negative balance is a working state, not a corruption

## Deduction is one statement

Reading a quantity, deciding in the application and writing it back loses a sale whenever two
tablets sell the same drink in the same second. The arithmetic belongs inside the statement:

```sql
UPDATE stock_balances SET quantity = quantity - $1, updated_at = now()
WHERE id = $2 RETURNING quantity
```

## Open: what the FIFO order is keyed on

Batches are walked oldest first, and "oldest" needs a column.

- **`updated_at`**, which the legacy system uses. Topping up an old batch moves it to the back of
  the queue, so the stock that has been there longest is consumed last
- **`created_at`**, which keeps a batch where it was. Closer to what first-in-first-out means

Nothing binds this design to the legacy behaviour — there is no data to migrate — and `created_at`
looks right. Not decided; see [_todo.md](../_todo.md).

Either way the ordering is approximate, because a batch is keyed by price: two deliveries at one
price are one row, and which of them is being consumed is not a question the table can answer.
