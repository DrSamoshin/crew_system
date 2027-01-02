---
title: Refunds
type: page
tags: [crew_system, operations, selling, refunds, stock]
sources: []
related: [_index.md, order.md, statuses.md, ../stock/balances.md, ../stock/inventory.md, ../economics/month-close.md, ../access/rights-and-roles.md, ../_todo.md, orders.md, order-transactions.md, ../supply/restocking.md]
updated: 2027-01-02
stable: false
---

# Refunds

## A refund adds rows and changes nothing

The original line is never modified. A refund writes its own row, copying the name, the price and
the discount from the original and pointing back at it, so the document keeps both what was sold and
what came back.

**The refundable count is the original minus what has already been returned.** An order every line
of which has been fully returned is refunded.

## Any completed order, whole or in part

**A refund is made of a completed order only, and a reason may be written.** A delivery not taken, a complaint a day later or a
mistake at the counter are one and the same act. The reason is a free text and optional. Decided 2026-12-28; the reason added
2026-12-30.

**A guest who changes their mind while the order is in progress** gets their money the same way: the order is completed, then
refunded. Its ingredients are written off even if nothing was poured, and the next count puts that right. Decided 2026-12-30.

- **By line and quantity**: one cake of two, or everything. An order may be refunded several times, until nothing is left of it
- **For each line it is chosen whether the goods came back** into stock or are lost; lost is the default
- **The delivery price** is given back whole or not at all
- **An order refunded whole is shown as Refunded**, one refunded in part as Partly refunded. Neither is a status that somebody
  sets: both are read from its refund rows
- Money itself moves outside the system, and the refund says [how it was given back](#how-the-money-was-given-back)

### An order with a shipment

- **While its shipment is open the order is not refunded**: the shipment ends first, received, cancelled or not accepted
- **Shipped again, it holds what was not refunded.** One refunded whole is not shipped again. When it was made for a
  [restocking](../supply/restocking.md#deciding) and nothing of it was received, the lines of the restocking wait for another decision. Decided 2027-01-02
- **What another point has received is not refunded by hand**: the goods are in its stock, and come back by an order the other
  way — see [goods going back](../transfers/shipment-and-receipt.md#goods-going-back)

### Accepted fewer than sent

Between points the system makes the refund itself, when a point [accepts](../transfers/shipment-and-receipt.md#what-a-receipt-does) fewer than
were sent: for the missing quantity, at its share of the line's sum, as not returned. The sender gives back the income and
keeps the cost. If the goods are found after all, the next [count](../stock/inventory.md) brings them back. Decided 2026-12-28.

## How the money was given back

**A refund is a [transaction](order-transactions.md) below zero, with a method of its own**: paid by card, given back in cash is taken from the cash of the day, so the day agrees with the
till. The method the order was paid by is chosen beforehand, and is changed when it was otherwise. Decided 2027-01-01, was: a refund went by the method of the order.

## Two totals, both correct

Lists and responses net refunds out: a line's count is reduced by what was returned against it, a
line reduced to zero disappears, and the total is recomputed from what survives.

The order's own stored total keeps the original amount. On a partly refunded order the two figures
differ, and they answer different questions — what was sold, and what stands now.

## Whether goods come back is a flag

**Available only for a stored product.** A cappuccino has nothing to return: it is not stored, and
what the sale deducted was beans and milk that are now in a cup. The flag is structurally absent
rather than switched off, the same shape as an internal discount being absent when selling to a
guest.

**Two values, not three.** Returned in good order, or not returned. Goods that come back spoiled are
"not returned": economically they are identical to goods that were drunk — a loss the point carries
— and passing them through an arrival and an immediate write-off is bookkeeping theatre.

**Goods come back at the last known price**, the same rule an
[inventory count](../stock/inventory.md) uses. The cost of the original sale is not available at the
moment of the refund: it is a sum over the whole order's movements, and no line carries it. A convenient consequence: the
[last price](../stock/balances.md#the-last-price) is that of the batch goods entered last, so a return tops that batch up instead of
creating another.

## A refund is dated the day it happens

Not the day of the original order. This follows the standing rule that a correction is a document in
the current period — see [month-close](../economics/month-close.md). Refunding a January order in
February reverses revenue in February and returns goods in February; the link to the original stays
a reference.

The legacy system dated a refund with the original order's date, which would rewrite a closed month.
It is the one place this design deliberately departs from it.

A small asymmetry comes with the rule: January gave up cost at January's prices and February takes
goods back at February's, so a price change between them leaves a few cents unaccounted. It is not
worth correcting.

## Staff refund without asking

A refund happens at the counter, usually to undo a mistake made a minute earlier, and whoever may sell may refund: it is one
right, `sales` — see [rights-and-roles](../access/rights-and-roles.md#stock-and-the-catalogue). The refund says who made it.

The gap this leaves is named rather than hidden: a member of staff who refunds a cash sale and keeps
the money cannot be caught by anything in the system: there is no till reconciliation to compare
counted money against recorded sales. Once a tablet sells as the point there will be no name on the refund
either — see [authentication](../access/authentication.md) and [_todo.md](../_todo.md).
