---
title: Stock
type: topic-index
tags: [crew_system, operations, stock]
sources: []
related: [../_index.md, balances.md, movements.md, inventory.md, stock-balances.md, stock-movements.md, productions.md, ../catalog/product.md, ../transfers/shipment-and-receipt.md, ../economics/month-close.md, ../schema.md]
updated: 2026-09-20
stable: false
---

# Stock

What is physically at a point, what it cost, and every event that changes either. The hub the other
blocks touch: production puts things into it, supply fills it, a sale empties it, a shipment moves
between two of them.

## Logic

- [balances.md](balances.md) — batches, how a deduction walks them, and why a balance may be
  negative
- [movements.md](movements.md) — every event that changes a balance, and when each one fires
- [inventory.md](inventory.md) — counting, and what happens to the difference

## Tables

- [stock_balances](stock-balances.md) — a batch, and the statement a deduction has to be
- [stock_movements](stock-movements.md) — every change, append-only, with its parent when it has
  one
- [productions](productions.md) — a recipe run as a document, writing the movements it causes

Only a product marked **stored** has a balance — see [products](../catalog/product.md#two-flags).
A point has one stock; separate storage places within it are not modelled.
