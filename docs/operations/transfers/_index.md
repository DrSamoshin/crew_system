---
title: Transfers
type: topic-index
tags: [crew_system, operations, transfers]
sources: []
related: [../_index.md, shipment-and-receipt.md, ../selling/orders.md, ../stock/stock-movements.md, ../points/capabilities.md, ../catalog/pricing.md, ../schema.md, ../supply/_index.md]
updated: 2026-09-20
stable: false
---

# Transfers

Goods moving from one point to another: a sale on one side, a receipt of stock on the other, and a
loss if the two do not agree.

## Logic

- [shipment-and-receipt.md](shipment-and-receipt.md) — the two steps, what the receipt closes, and
  who carries a shortage

## No tables of its own

An internal shipment **is an order** with another point as its counterparty, so it needs no document
beside the one it already is:

| What a transfer needs | Where it lives |
|---|---|
| Who sends, who receives | `orders.point_id` and `orders.counterparty_point_id` |
| What and how much | `order_lines`, with `dispatched_quantity` beside `quantity` |
| At what price | The `internal` channel price, snapshotted on the line |
| Where it has got to | The order's status, and `dispatched_at` |
| What moved | Two `stock_movements` carrying the same `order_id` |

A `transfers` table was declared in an early draft of
[stock_movements](../stock/stock-movements.md) and removed here: it would have held a sender, a
receiver and a set of lines that the order already holds, and a second identifier for movements that
belong to one document.

This is what treating an internal movement as an order was for. It looked at the time like a tidy
way to describe a relationship; it turns out to remove a table, a foreign key and a whole class of
question about which of two records is authoritative.
