---
title: Receiving Goods
type: page
tags: [crew_system, operations, supply, batches, corrections]
sources: []
related: [_index.md, ../stock/balances.md, ../stock/inventory.md, ../stock/movements.md, ../access/rights-and-roles.md, ../economics/month-close.md, ../_todo.md, ../stock/stock-balances.md]
updated: 2026-09-19
stable: false
---

# Receiving Goods

## One line at a time

A supply records a point, a product, a quantity and a price. **There is no delivery document**: a
van bringing twelve positions is twelve supplies, not one invoice with twelve lines.

The price is entered as **a price per unit or a total for the quantity, exactly one of the two**. An
invoice says "10 kg for 85.00" rather than "8.50 per kg", and dividing in one's head is where a
wrong figure comes from.

## What it does to stock

A supply is a movement in, priced at what was paid. It tops up the batch at that price, or creates
one, and a supply into a negative batch **overwrites that batch's price** — the negative is a debt,
and the supply is what pays it. All of that is [stock's](../stock/balances.md).

Entering supplies is not optional bookkeeping: **a negative balance blocks the month close**, so a
month cannot be reported until its deliveries are in at the prices they were bought at.

## There is no supplier

A supply does not record who it came from. Nothing in the system answers where the money went, or
whether beans are cheaper from one roastery than another; the invoice in the folder does.

A **return to a supplier is a write-off** — there is no counterparty to return anything to, and the
economic effect is the same: goods left and no revenue came.

## Nothing else is on a supply

No freight, no packaging charge, no customs. A delivery charge is a cost of the point, not part of
what the goods cost, so beans from a distant roastery and a near one are recorded as costing the
same per kilogram.

## A supply cannot be edited

Once written it stands, and mistakes are corrected by the mechanism that matches the mistake:

| Wrong | Corrected by |
|---|---|
| Quantity | An [inventory count](../stock/inventory.md) — add what is there, remove what is not |
| Price | [Changing the batch's price](../stock/balances.md#changing-a-batchs-price) |

An inventory count cannot repair a wrong price, because it values what it finds at the last known
price — which is the wrong one. That is why the two corrections are separate mechanisms rather than
one.

## Rights

Entering a supply is a right of its own; which presets hold it is not yet assigned — see
[_todo.md](../_todo.md).
