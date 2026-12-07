---
title: Supply
type: topic-index
tags: [crew_system, operations, supply]
sources: []
related: [../_index.md, supply.md, ../stock/balances.md, ../stock/inventory.md, ../stock/stock-movements.md, ../transfers/_index.md]
updated: 2026-09-20
stable: false
---

# Supply

Goods arriving at a point from outside the business.

## Logic

- [supply.md](supply.md) — what a supply records, what it does to a batch, and how a mistake is
  corrected

## No tables of its own

A supply **is a movement**, of type `supply`, with no parent document — see
[stock_movements](../stock/stock-movements.md#types). There is no delivery note to hold lines
together, no supplier to reference and nothing carried besides the quantity and the price, so a
table would have one row for every movement and nothing in it.

It is the thinnest block in the system on purpose, and the second after
[transfers](../transfers/_index.md) to need no table — both for the same reason, that what they
describe already exists as something else.
