---
title: Stock
type: topic-index
tags: [crew_system, operations, stock]
sources: []
related: [../_index.md, balances.md, movements.md, inventory.md, stock-balances.md, stock-movements.md, ../catalog/product.md, ../transfers/shipment-and-receipt.md, ../economics/month-close.md, ../schema.md, inventories.md, ../supply/supply.md, ../selling/order.md, ../transfers/_index.md, ../access/rights-and-roles.md, ../_todo.md, ../points/points.md, ../economics/costs.md, ../../web/stock.md, ../../first-feature.md, conversion.md, ../supply/restocking.md]
updated: 2026-12-29
stable: false
---

# Stock

What is physically at a point, what it cost, and every event that changes either. **Every point has a
stock of its own**; separate storage places within it are not modelled. Discussed and decided 2026-12-26
and 2026-12-27.

```
supply ──────────► stock of a point ◄──── shipment accepted ◄──── order of another point
                    │      ▲
      ingredients   ▼      │ order to stock
       and goods   order ──┘
                    │
                    └────► a guest, or another point
```

An **order** takes ingredients and ready goods out of stock and makes what has to be made. A **shipment** brings what an order
gave to where it goes.

## Logic

- [balances.md](balances.md) — batches, how a deduction walks them, what is reserved and available, and
  why a balance may be negative
- [movements.md](movements.md) — every event that changes a balance, and when each one fires
- [conversion.md](conversion.md) — one ingredient into another: a pack opened, beans for the drinks
- [inventory.md](inventory.md) — counting, and what happens to the difference

## Tables

- [stock_balances](stock-balances.md) — a batch, and the statement a deduction has to be
- [stock_movements](stock-movements.md) — every change, append-only, with its document when it has one
- [inventories, inventory_lines](inventories.md) — a count and what was found

## Neighbours

- [Supply](../supply/supply.md) — goods bought
- [Restocking](../supply/restocking.md) — limits, and asking for what runs out
- [Order to stock](../selling/order.md#an-order-to-stock) — goods made
- [Requests and shipments](../transfers/_index.md) — goods asked for and moved, to a point or to a guest

## Rights

Three features on a point — `stock`, `inventory`, `prices` — see
[rights-and-roles](../access/rights-and-roles.md#stock-and-the-catalogue).
