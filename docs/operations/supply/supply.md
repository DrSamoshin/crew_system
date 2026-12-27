---
title: Receiving Goods
type: page
tags: [crew_system, operations, supply, batches, corrections]
sources: []
related: [_index.md, ../stock/balances.md, ../stock/inventory.md, ../stock/movements.md, ../access/rights-and-roles.md, ../economics/month-close.md, ../_todo.md, ../stock/stock-balances.md, ../economics/costs.md, ../selling/order.md, ../stock/_index.md]
updated: 2026-12-27
stable: false
---

# Receiving Goods

## One line at a time

A supply records a point, an ingredient, a quantity, a price and a **date — today by default**.
**There is no delivery document**: a van bringing twelve positions is twelve supplies, not one invoice
with twelve lines. Confirmed 2026-12-26.

- **The quantity** is entered in the card's unit, or in kilograms and litres
- **The price is entered as a price per kilogram, litre or piece, or as a total for the quantity, exactly one
  of the two.** An invoice says "10 kg for 85.00" rather than "8.50 per kg", and dividing in one's head is
  where a wrong figure comes from. A price of zero is allowed: a gift from a roastery
- **The date** may be earlier than today and not later, and not before the last count of that product — see
  [movements](../stock/movements.md#the-day-of-a-movement)

## What it does to stock

A supply is a movement in, priced at what was paid. It tops up the batch at that price, or creates
one, and a supply into a negative batch **overwrites that batch's price** — the negative is a debt,
and the supply is what pays it. All of that is [stock's](../stock/balances.md).

## There is no supplier

A supply does not record who it came from. Nothing in the system answers where the money went, or
whether beans are cheaper from one roastery than another; the invoice in the folder does. Confirmed
2026-12-26.

Goods returned to a supplier leave through a [count](../stock/inventory.md): the balance is what is there.

## Nothing else is on a supply

No freight, no packaging charge, no customs. A delivery charge is a [cost](../economics/costs.md) of the
point, not part of what the goods cost.

## A supply cannot be edited

Once written it stands, and mistakes are corrected by the mechanism that matches the mistake:

| Wrong | Corrected by |
|---|---|
| Quantity | A [count](../stock/inventory.md) — add what is there, remove what is not |
| Price | [Changing the batch's price](../stock/balances.md#changing-a-batchs-price) |

A count cannot repair a wrong price, because it values what it finds at the last known price — which is
the wrong one.

## Rights

`stock.edit` at the point. Whoever enters a supply types its price from the invoice; the prices already in
stock are seen with `prices.view` — see
[rights-and-roles](../access/rights-and-roles.md#stock-and-the-catalogue).
