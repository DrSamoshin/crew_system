---
title: The Order
type: page
tags: [crew_system, operations, selling, order, numbering, payment]
sources: []
related: [_index.md, statuses.md, refunds.md, ../catalog/pricing.md, ../catalog/product.md, ../stock/movements.md, ../discounts/directory.md, ../customers/identification.md, ../economics/month-close.md, ../_todo.md, ../points/points.md, ../access/authentication.md, orders.md, ../catalog/product-point-prices.md, ../economics/costs.md, ../stock/stock-movements.md, ../transfers/requests.md, ../transfers/shipment-and-receipt.md, ../points/capabilities.md, ../catalog/recipes.md, ../stock/balances.md, ../supply/supply.md, ../transfers/_index.md, ../stock/_index.md, ../../web/stock.md]
updated: 2026-12-28
stable: false
---

# The Order

**An order is what a point takes into work**: it makes what has to be made, takes what lies ready, and hands the result to
somebody or puts it into stock. It is one entity for a coffee shop and for a workshop. Only an order is paid for, and only
an order brings income. Decided 2026-12-28.

## Four types

The type says how the result is handed over. An order has one.

| Type | The result goes | Paid | Built |
|---|---|---|---|
| **On site** | to a guest, here | by the guest | with guests' orders |
| **Takeaway** | to a guest, to go | by the guest | with guests' orders |
| **Shipment** | to another point, or to a guest by delivery | by the guest; between points at the internal price | with stock |
| **To stock** | into this point's stock | no | with stock |

- **A point's settings say which types it works with** — see [order types](../points/capabilities.md)
- **The type does not depend on where the order came from**: with a request or without one, any type that is on may be chosen
- **The type of an open order may be changed.** Of a completed one too, among those that hand over to a customer, until its
  shipment has ended; what was paid does not change. To stock is not among them: nobody paid for it. While shipment is the
  only one built there is nothing to change to

## From a request or without one

**One [request](../transfers/requests.md), one order, one shipment.** Three coffee shops that ask are three orders. Decided
2026-12-28. An order without a request is written by whoever takes it into work: a telephone call, milk for a neighbour,
a batch for tomorrow.

The request is what somebody wanted and stays as it was asked; the order is what the point does, and may hold more, less or
other products.

## An open order

A coffee shop asks for 30 croissants and 2 cheesecakes; the workshop has 10 croissants and 2 cheesecakes.

- **Each line is taken from stock, made, or both**: 10 croissants from stock and 20 to make, 2 cheesecakes from stock. The
  system proposes everything that is [available](../stock/balances.md#on-hand-reserved-available); whoever runs the order may
  change it, never above what is available. An order to stock takes nothing from stock
- **It reserves at once**: the ready goods it takes, and by recipe the ingredients of what it has to make. Decided
  2026-12-28
- **A shortage of ingredients warns and does not block**: the order is opened, and the shortage says what to buy
- **It may be changed until it is completed**: products, quantities, the type and to whom; or cancelled, and a new one
  written. Nothing has left stock, so nothing returns
- **A product without a recipe is never made.** An order to ship may hold more of it than is available: the rest is
  **missing** and has to be bought, and the order is opened all the same. Six bottles of syrup are available and ten were
  asked for: six are reserved, four are missing. Once they are bought, whoever runs the order takes them from stock as any
  goods, or changes the order to six. Decided 2026-12-28

## Completing an order

One act, on one day, the point's day of the act:

1. **What was to make is made**: its ingredients leave stock by [recipe](../catalog/recipes.md#when-a-recipe-runs)
2. **The goods leave stock** at cost. Those of an order to stock enter it instead
3. **The payment is recorded**: a guest's order asks how it was paid, and is not completed without it
4. **The income is written**: what the guest paid, or the internal price of what goes to another point
5. **An order of the type Shipment gets its [shipment](../transfers/shipment-and-receipt.md)**, ready to go, with exactly
   what the order holds

- **Income is counted by payment, on the day the order is completed**, and its cost on the same day, so the two never land in
  different months. Decided 2026-12-28; it replaces income counted when the goods are accepted
- **Nothing unpaid leaves**: the shipment does not exist before the order is completed
- **It is never completed by itself**, even with everything in stock: until then somebody may still change it
- **Made fewer than hoped**: the order is changed to what there is, then completed. **Made more**: the rest is an order to
  stock of its own, and the next order takes it from there
- **What it takes from stock has to be there.** While it is not, an order that hands over cannot be completed: goods that do
  not exist cannot be given. The same while a product without a recipe is [missing](#an-open-order)
- **Lines are worked through in their order**, so dough made in the first line can go into croissants of the second
- **What leaves stock is shown at the price of each ingredient**: of its supply, or the internal price of what the point
  prepared itself — see [pricing](../catalog/pricing.md#what-an-ingredient-costs-in-a-calculation)

**A completed order is not edited.** What went wrong after it is a [refund](refunds.md); an order to stock is
[cancelled](#cancelling-a-completed-order-to-stock) instead.

### Between points nobody pays

A coffee shop gives the workshop no money, so no method is asked. Completing the order is the workshop's income at the
**internal price** of the goods, or at their cost when they have none — see
[pricing](../catalog/pricing.md#the-internal-price-travels-with-the-goods). The coffee shop has the goods at that same sum when
it accepts them. Accepted fewer than sent, the system writes a [refund](refunds.md#accepted-fewer-than-sent) for the
rest: the coffee shop pays for what it received, and the loss stays with the workshop. Decided 2026-12-28.

## An order to stock

A baker makes sixty croissants for tomorrow. It is nobody's yet: it is not paid for, brings no income, and the next orders
take from it, all or a part.

1. **It is opened** with products and planned quantities
2. **It is completed** with the quantity really made, line by line. The ingredients of that quantity leave stock, and the
   products enter it at their material cost, with the internal price of the moment

- **Ingredients go for what was made**, not for what was planned: planned 60, made 57, written off for 57
- **Opening and completing may be one step**: "made 57" is entered in the evening
- **Only a product kept in stock and with a recipe** can be in it
- **It has a day**, today by default, as a [supply](../supply/supply.md) does

### Cancelling a completed order to stock

Decided 2026-12-27. The products leave stock and the ingredients come back, at the figures and on the day the
order moved them. It stays in the list as cancelled, with who did it and when. It is refused, with the reason
named, when:

- any of its products or ingredients was [counted](../stock/inventory.md) since: the count has set the balance
- what it made is not all [available](../stock/balances.md#on-hand-reserved-available) any more: handed over, reserved
  or used in another order

After that a wrong quantity is corrected by a count.

## A guest's order

How a line is priced and what an order keeps of its payment. A delivery, an order of the type Shipment for a guest, uses the
external price, the total and the method already with stock; discounts, accounts and selling at a counter come with
guests' orders.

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

**One method per order**, recorded as a fact when the order is [completed](#completing-an-order), rather than tracked as a
balance.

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

Whatever the type: an open order has taken nothing, only [reserved](#an-open-order), and cancelling it returns nothing. A guest's order takes the
product itself if it is kept in stock, or its recipe's ingredients if it is not — see
[product](../catalog/product.md#what-the-marks-decide). A deduction never fails.

## No cost in the order

A line carries what was charged, never what it cost. The cost is on the
[stock movements](../stock/stock-movements.md#a-movement-knows-its-amount) the order caused.

## Numbering

Per point, per day, assigned as the order is written, one sequence for every type. Two devices at one point placing an order in
the same second must not receive the same number, so the number is taken inside the insert rather
than read and then written.
