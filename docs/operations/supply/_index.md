---
title: Supply
type: topic-index
tags: [crew_system, operations, supply]
sources: []
related: [../_index.md, supply.md, ../stock/balances.md, ../stock/inventory.md, ../stock/stock-movements.md, ../transfers/_index.md, restocking.md, restocks.md]
updated: 2026-12-29
stable: false
---

# Supply

Goods arriving at a point from outside the business, and how a point asks for what runs out.

## Logic

- [supply.md](supply.md) — what a supply records, what it does to a batch, and how a mistake is
  corrected

- [restocking.md](restocking.md) — limits, what is low, the restock request, and deciding where each thing comes from

## Tables

- [stock_limits, restocks, restock_lines](restocks.md)

## A supply has no table

A supply **is a movement**, of type `supply`, with no parent document — see
[stock_movements](../stock/stock-movements.md#types). There is no delivery note to hold lines
together, no supplier to reference and nothing carried besides the quantity and the price, so a
table would have one row for every movement and nothing in it.
