---
title: Refunds
type: page
tags: [crew_system, operations, selling, refunds, stock]
sources: []
related: [_index.md, order.md, statuses.md, ../stock/balances.md, ../stock/inventory.md, ../economics/month-close.md, ../access/rights-and-roles.md, ../_todo.md, orders.md]
updated: 2026-09-20
stable: false
---

# Refunds

## A refund adds rows and changes nothing

The original line is never modified. A refund writes its own row, copying the name, the price and
the discount from the original and pointing back at it, so the document keeps both what was sold and
what came back.

**The refundable count is the original minus what has already been returned.** An order every line
of which has been fully returned is refunded.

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
moment of the refund — material cost is calculated at the month close and no line carries it — and
recomputing it for one row would mean walking a month of movements. A convenient consequence: the
last known price is the current last batch's price, so a return tops that batch up instead of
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

A refund happens at the counter, usually to undo a mistake made a minute earlier, and it is held by
whoever is standing there — see [rights-and-roles](../access/rights-and-roles.md).

The gap this leaves is named rather than hidden: a member of staff who refunds a cash sale and keeps
the money cannot be caught by anything in the system. There is no till reconciliation to compare
counted money against recorded sales, and no name on the refund either, since nobody signs into a
tablet — see [authentication](../access/authentication.md) and [_todo.md](../_todo.md).
