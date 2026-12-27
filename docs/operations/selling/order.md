---
title: The Order
type: page
tags: [crew_system, operations, selling, order, numbering, payment]
sources: []
related: [_index.md, statuses.md, refunds.md, ../catalog/pricing.md, ../catalog/product.md, ../stock/movements.md, ../discounts/directory.md, ../customers/identification.md, ../economics/month-close.md, ../_todo.md, ../points/points.md, ../access/authentication.md, orders.md, ../catalog/product-point-prices.md, ../economics/costs.md, ../stock/stock-movements.md, ../transfers/requests.md, ../transfers/shipment-and-receipt.md, ../points/capabilities.md, ../catalog/recipes.md, ../stock/balances.md, ../supply/supply.md, ../transfers/_index.md, ../stock/_index.md, ../../web/stock.md]
updated: 2026-12-27
stable: false
---

# The Order

**An order is making something**: ingredients leave stock by recipe, and the result is handed to a guest or put
into stock. It is one entity for a coffee shop and for a workshop. Decided 2026-12-27; it replaces an order with
another point as its counterparty, which is now a [shipment](../transfers/shipment-and-receipt.md).

## Three types

| Type | The result goes | Built |
|---|---|---|
| **On site** | to a guest, here | with guests' orders |
| **Takeaway** | to a guest, to go | with guests' orders |
| **To stock** | into this point's stock | with the first release of stock |

**A point's settings say which types it works with** — see [order types](../points/capabilities.md). A
workshop usually has only the third; a coffee shop that makes its own syrup has all three.

**The customer** is a guest, or, for an order to stock, the point itself.

## An order to stock

A baker makes sixty croissants. Decided 2026-12-27:

1. **It is opened** with products and planned quantities: by hand, or from
   [what the point has to make](../transfers/requests.md#what-a-point-has-to-make). Nothing leaves stock
2. **It is completed** with the quantity really made, line by line. The ingredients of that quantity leave stock,
   and the products enter it at their material cost, with the internal price of the moment

- **Ingredients go for what was made**, not for what was planned: planned 60, made 57, written off for 57 —
  see [recipes](../catalog/recipes.md#when-a-recipe-runs)
- **Opening and completing may be one step**: "made 57" is entered in the evening
- **Only a product kept in stock and with a recipe** can be in it
- **A shortage of ingredients warns and does not block** — see
  [balances](../stock/balances.md#a-shortage-warns-and-never-blocks-making-or-selling)
- **What leaves stock is shown at the price of each ingredient**: of its supply, or the internal price of what the
  point prepared itself — see [pricing](../catalog/pricing.md#what-an-ingredient-costs-in-a-calculation)
- **Lines are worked through in their order**, so dough made in the first line can go into croissants of the
  second
- **It has a day**, today by default, as a [supply](../supply/supply.md) does
- **After it, the system offers shipments** for accepted requests
- **A completed one is not edited but may be cancelled** and entered again

### Cancelling a completed order to stock

Decided 2026-12-27. The products leave stock and the ingredients come back, at the figures and on the day the
order moved them. It stays in the list as cancelled, with who did it and when. It is refused, with the reason
named, when:

- any of its products or ingredients was [counted](../stock/inventory.md) since: the count has set the balance
- what it made is not all [available](../stock/balances.md#on-hand-reserved-available) any more: shipped, reserved
  or used in another order. An open shipment is cancelled first

After that a wrong quantity is corrected by a count.

## A guest's order

Everything below is described for the block of guests' orders and is not built with stock.

### Lines

A line snapshots the **name, the category and the price** at the moment it is placed, and carries a
count and a discount. A later change to any of them never moves what was already sold.

**The total is rounded per line, and the order is the sum of rounded lines** — not the rounding of a
sum:

```
line total = price x count x (100 - discount) / 100, rounded half up to 2 places
order total = sum of line totals
```

A discount comes from the directory and is never typed — see
[discounts](../discounts/directory.md).

### Payment

**One method per order**, recorded as a fact rather than tracked as a balance.

There is no deferred payment and no debt: the order records that a sale happened, and an invoice
that was never settled is the bookkeeper's business, not the system's.

The method matters to economics because it costs something: acquiring is a cost of selling, calculated from a
rate per method — see [costs](../economics/costs.md#the-cost-of-selling-is-calculated-not-entered).

### A customer's account is optional

A guest order may carry one, and most do not. The counter never looks anybody up: the till shows a
link to the order, and a guest who scans it attaches themselves — see
[identification](../customers/identification.md).

### Businesses

Selling to a business, at its own price, is a kind of customer added after guests' orders.

## Stock moves when the order is completed

Whatever the type: an open order has taken nothing and cancelling it returns nothing. A guest's order takes the
product itself if it is kept in stock, or its recipe's ingredients if it is not — see
[product](../catalog/product.md#what-the-marks-decide). A deduction never fails.

## No cost in the order

A line carries what was charged, never what it cost. The cost is on the
[stock movements](../stock/stock-movements.md#a-movement-knows-its-amount) the order caused.

## Numbering

Per point, per day, assigned as the order is written, one sequence for every type. Two devices at one point placing an order in
the same second must not receive the same number, so the number is taken inside the insert rather
than read and then written.
