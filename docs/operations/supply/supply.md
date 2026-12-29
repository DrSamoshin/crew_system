---
title: Receiving Goods
type: page
tags: [crew_system, operations, supply, batches, corrections]
sources: []
related: [_index.md, ../stock/balances.md, ../stock/inventory.md, ../stock/movements.md, ../access/rights-and-roles.md, ../economics/month-close.md, ../_todo.md, ../stock/stock-balances.md, ../economics/costs.md, ../selling/order.md, ../stock/_index.md, ../../web/stock.md, ../stock/conversion.md, restocking.md]
updated: 2026-12-29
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

A supply may close a line of a [restock request](restocking.md#receiving-what-was-ordered); most fields are then filled in.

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

## A mistake in a supply

A supply is not edited. Decided 2026-12-27:

| When | Corrected by |
|---|---|
| The product was not counted since | **Cancelling the supply** and entering it again |
| It was counted since | Nothing to do for the quantity: the count has set it. A wrong price — [changing the batch's price](../stock/balances.md#changing-a-batchs-price) |

**Cancelling takes the quantity back out at the price it came in at**, as a movement on the supply's own day.
What was already used stays used, so the balance may go below zero until the right supply is entered. The
cancelled supply stays in the history, with who cancelled it and when. It is cancelled once.

Without this, 100 kg typed for 10 would be found by the next count as 90 kg missing and reach the month as
goods used.

## Rights

`stock.edit` at the point, for entering and for cancelling. Whoever enters a supply types its price from the invoice; the prices already in
stock are seen with `prices.view` — see
[rights-and-roles](../access/rights-and-roles.md#stock-and-the-catalogue).
