---
title: The Order
type: page
tags: [crew_system, operations, selling, order, numbering, payment]
sources: []
related: [_index.md, statuses.md, refunds.md, ../catalog/pricing.md, ../catalog/product.md, ../stock/movements.md, ../discounts/directory.md, ../customers/identification.md, ../economics/month-close.md, ../_todo.md, ../points/points.md, ../access/authentication.md, orders.md, ../catalog/product-point-prices.md, ../economics/costs.md, ../stock/stock-movements.md, ../transfers/requests.md, ../transfers/shipment-and-receipt.md, ../points/capabilities.md, ../catalog/recipes.md, ../stock/balances.md, ../supply/supply.md, ../transfers/_index.md, ../stock/_index.md, ../../web/stock.md, tags.md, ../catalog/consumables.md, ../../web/sales.md, order-transactions.md]
updated: 2027-01-02
stable: false
---

# The Order

**An order is what a point takes into work**: it makes what has to be made, takes what lies ready, and hands the result to
somebody or puts it into stock. It is one entity for a coffee shop and for a workshop. Only an order brings income. Decided
2026-12-28.

## Four types

The type says how the result is handed over. An order has one.

| Type | The result goes | Paid | Built |
|---|---|---|---|
| **On site** | to a guest, here | by the guest | with sales |
| **Takeaway** | to a guest, to go | by the guest | with sales |
| **Shipment** | to another point, or to a guest by delivery | by the guest; between points at the internal price | with stock |
| **To stock** | into this point's stock | no | with stock |

- **A point's settings say which types it works with** — see [order types](../points/capabilities.md)
- **The type does not depend on where the order came from**: with a request or without one, any type that is on may be chosen
- **Only on site and takeaway change into each other**, while the order is in progress. An order for a point is not made one to stock, nor the other way: it is cancelled and a
  new one written. Decided 2027-01-01. Of the two the
  type decides which [consumables](../catalog/consumables.md) leave stock. What was paid does not change. Of a completed order nothing changes but its tags and comment. Decided
  2026-12-30

## From a request or without one

**One [request](../transfers/requests.md), one order, one shipment.** Three coffee shops that ask are three orders. Decided
2026-12-28. An order without a request is written by whoever takes it into work: a telephone call, milk for a neighbour,
a batch for tomorrow.

The request is what somebody wanted and stays as it was asked; the order is what the point does, and may hold more, less or
other products. They are changed into what the point can do **before the order is written**, and until then the request is not accepted — see
[requests](../transfers/requests.md#statuses). Decided 2027-01-01.

## An open order

A coffee shop asks for 30 croissants and 2 cheesecakes; the workshop has 10 croissants and 2 cheesecakes.

- **The order says what is to be handed over and how much, and nothing more**: 30 croissants. What is taken from the shelf and what is baked is decided by whoever makes it, and no
  screen divides a line into the two. Decided 2027-01-01, was: each line had a part from stock and a part to make
- **It reserves at once**, by the rule of [completing](#completing-an-order): ready goods as far as they are available, and by recipe the ingredients of the rest. The system counts it and
  asks nobody. Decided 2026-12-28
- **A shortage of ingredients warns and does not block**: the order is opened, and the shortage says what to buy
- **It may be changed until it is completed**: products, quantities, the day and to whom; or cancelled, and a new one
  written. Nothing has left stock, so nothing returns. **A guest's order is paid already**, so its lines are fixed and it is not
  cancelled — see [a guest pays first](#a-guest-pays-first)
- **A product without a recipe is never made.** An order to ship may hold more of it than is available: the rest is
  **missing** and has to be bought, and the order is opened all the same. Six bottles of syrup are available and ten were
  asked for: six are reserved, four are missing. It is said as a warning and [blocks nothing](#completing-an-order). Once they are bought, nothing is missing any more; or the order is changed to
  six. Decided 2026-12-28

## Completing an order

One act, on one day, the point's day of the act:

1. **Ready goods leave stock first**, as many as the order holds and the point has: of 30 croissants the 10 on the shelf. What other open orders reserved earlier is not touched
2. **The rest is made**: its ingredients leave stock by [recipe](../catalog/recipes.md#when-a-recipe-runs), for 20 croissants. Nobody is asked how many were baked; whoever baked more than
   that writes the surplus as an order to stock. Decided 2027-01-01. So it is for another point; a guest's order takes what
   [its product says](#stock-moves-when-the-order-is-completed), and an order to stock makes all of it and puts it into stock. All of it leaves at cost
3. **The consumables leave stock**, by the type of the order — see [consumables](../catalog/consumables.md)
4. **The income of an order for another point is written**: the internal price of what goes there. A guest's income was written
   when they paid
5. **An order of the type Shipment gets its [shipment](../transfers/shipment-and-receipt.md)**, ready to go, with exactly
   what the order holds

- **What a guest paid is income of the day they paid**, whenever the order is completed; its cost stands on the day of
  completion. A cake paid on the 30th and taken on the 2nd has its income and its cost in two months, and that is accepted: such
  orders are rare. **Between points** income and cost both stand on the day of completion. Decided 2026-12-30; it replaces a
  guest's income counted at completion
- **Nothing unpaid leaves**: a guest's order does not exist unpaid
- **It is never completed by itself**, even with everything in stock: until then somebody may still change it
- **Made fewer than hoped**: the order is changed to what there is, then completed. **Made more**: the rest is an order to
  stock of its own, and the next order takes it from there
- **An order is completed whatever the stock says**, a guest's and one for another point alike, and the balance goes [below zero](../stock/balances.md#a-shortage-warns-and-never-blocks-making-or-selling):
  what is in the hand exists even when its supply was not entered. Decided 2026-12-30 for guests, 2027-01-02 for points, was: an order
  for a point waited while a product without a recipe was missing
- **For another point a product without a recipe leaves whole**, the [missing](#an-open-order) part too: 1 kg of peanut paste with none in stock leaves −1 kg, at a price of zero if
  the point never had it, until [the first supply gives it its price](../stock/balances.md#cost-is-zero-only-before-the-first-arrival). The shipment holds the full quantity, and a point
  that gets less [accepts less](../transfers/shipment-and-receipt.md)
- **The till says nothing about a shortage; an order for a point names what is missing**, as a warning beside Complete
- **Lines are worked through in their order**, so dough made in the first line can go into croissants of the second
- **What leaves stock is shown at the price of each ingredient**: of its supply, or the internal price of what the point
  prepared itself — see [pricing](../catalog/pricing.md#what-an-ingredient-costs-in-a-calculation)

**A completed order is not edited.** What went wrong after it is a [refund](refunds.md); an order to stock is
[cancelled](#cancelling-a-completed-order-to-stock) instead.

### Between points nobody pays

**What the workshop earns so is internal income**, apart from revenue: no guest paid it. It stands on the day the order is
completed. For the point that received the goods they are an internal expense when they are used, as every product is — see
[costs](../economics/costs.md#between-own-points). Decided 2026-12-30.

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

Decided 2026-12-27. The products leave stock, the ingredients and the [consumables](../catalog/consumables.md) come back, at the figures and on the day the
order moved them. It stays in the list as cancelled, with who did it and when. It is refused, with the reason
named, when:

- any of its products or ingredients was [counted](../stock/inventory.md) since: the count has set the balance
- what it made is not all [available](../stock/balances.md#on-hand-reserved-available) any more: handed over, reserved
  or used in another order

After that a wrong quantity is corrected by a count.

## A guest's order

On site, takeaway or delivered: how it is paid, how a line is priced, and what else it carries. Discussed with the owner
2026-12-30. Orders are taken in the web client; an application joins later and follows the same rules.

### A guest pays first

**An order is written when the guest pays**: whoever takes it puts the products in, chooses the method and the order is **in
progress**. Unpaid guests' orders do not exist. Then it is made and completed.

- **A delivery opened before sales are released is not paid yet.** None is left: they are completed before the release, which waits
  until no guest's order is open. Nothing is built for them. Decided 2026-12-30
- **What needs no making** — a bottle of water, a cake from the display — is paid and completed in one step
- **A guest's [request](../transfers/requests.md#a-guests-request) may be paid at once.** Its order is then already paid; for an unpaid one the guest pays when the
  order is written
- **It is not cancelled.** A guest who changes their mind gets a [refund](refunds.md) after the order is completed
- **Sold is anything with an external price at the point**, a product without a recipe too: it brings its income and takes no
  ingredients, only its consumables. The till marks it in no way; the month report shows how much was sold so

### Lines

A line snapshots the **name, the category and the price** at the moment it is placed, and carries a
count and a discount. A later change to any of them never moves what was already sold.

**The total is rounded per line, and the order is the sum of rounded lines** — not the rounding of a
sum:

```
discount   = price x count x percent / 100, rounded half up to 2 places
line total = price x count - discount, rounded half up to 2 places
order total = sum of line totals
```

**A line has one discount or none**; discounts do not add up. "The whole order" gives one to every line at once. It comes from
the organisation's list and is never typed — see [discounts](../discounts/directory.md). Decided 2026-12-30.

### Payment

**One method per payment** — cash, card or transfer — with the sum and the day, recorded when the order is written, as a row of
[order_transactions](order-transactions.md). It is not a status: the status says how far the making has got. Decided 2026-12-30, rows of their own 2027-01-01.

**An order has one payment.** One by a request that was paid before takes the payment of the request, with its method and day, and is not changed. Decided 2027-01-01.

There is no deferred payment and no debt: the order records that a sale happened, and an invoice
that was never settled is the bookkeeper's business, not the system's.

The method matters to economics because it costs something: acquiring is a cost of selling, calculated from a
rate per method — see [costs](../economics/costs.md#the-cost-of-selling-is-calculated-not-entered).

### Tags and a comment

An order carries any number of [tags](tags.md) from the organisation's list, and a comment. Both change at any time, on a
completed order too; neither moves a price or the stock.

### A customer's account is optional

A guest order may carry one, and most do not. The counter never looks anybody up: the till shows a
link to the order, and a guest who scans it attaches themselves — see
[identification](../customers/identification.md).

Not built with sales.

### Businesses

Selling to a business, at its own price, is a kind of customer added later.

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
