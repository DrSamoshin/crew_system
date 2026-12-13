---
title: Shipment and Receipt
type: page
tags: [crew_system, operations, transfers, movement, losses]
sources: []
related: [_index.md, ../points/capabilities.md, ../catalog/pricing.md, ../catalog/product.md, ../stock/movements.md, ../economics/profit.md, ../economics/month-close.md, ../access/rights-and-roles.md, ../organisation/tenancy.md, ../_todo.md, ../selling/statuses.md, ../selling/_index.md, ../points/point.md, ../points/_index.md, ../economics/variance.md, ../stock/_index.md]
updated: 2026-09-20
stable: false
---

# Shipment and Receipt

## A movement is an internal sale

An internal shipment is an [order](../selling/order.md) like any other, with another point as its
counterparty and its own statuses — see [statuses](../selling/statuses.md).


A shipment from one point to another is a **sale** from the shipper's side and a receipt of goods
from the receiver's side. One operation, two meanings. The shipper books revenue at its price for the
internal channel; the receiver takes the goods onto its books at that same figure, which becomes its
cost of goods — see [pricing](../catalog/pricing.md).

A point ships only to points of **its own organisation** — see
[tenancy](../organisation/tenancy.md).

Marking the movement as internal matters only when the organisation consolidates. For a point it is
an ordinary sale and carries no special handling — see
[profit](../economics/profit.md#revenue-does-not-sum-profit-does).

## Two steps, not one

Movement is recorded twice: **shipment** and **receipt**, with the goods in transit in between.

A single atomic movement cannot express the situation that occurs in the first week: twenty
croissants left the kitchen and nineteen arrived. With one step the discrepancy has nowhere to
appear, and a lost box silently disappears from both points' economics. Recording movement in two
steps is the whole reason it is controlled at all.

## The receipt closes the transaction

A member of staff at the receiving point confirms the quantity on a tablet and may correct it. At
that moment four things happen together: ownership transfers, the shipper recognises revenue, the
receiver acquires the cost, and the goods leave transit.

From this the rest follows:

- **The amount of the sale is set by the receipt.** The kitchen sold nineteen
- **A shortage in transit is the shipper's loss.** Goods in transit belong to whoever sent them
- **A write-off after receipt is the receiver's loss.** Ownership passed; what happens to the goods
  afterwards is the owner's
- **Revenue is recognised on receipt, not on dispatch**, and so is the movement of stock

## No dispute procedure

The receiving side can declare a shortage and the shipper carries it. That asymmetry is real and is
answered by visibility rather than by process: a report of discrepancies **by receiving point and by
sender**, read from the difference between what was dispatched and what was accepted, both of which
the order keeps — see
[orders](../selling/orders.md#an-internal-order-carries-both-quantities). A point that is short
every week shows up within a month.

It is not by person. Nobody signs into a tablet, so the only name a receipt can carry is the point's
own — see [authentication](../access/authentication.md#who-was-at-the-counter).
An earlier draft said the report named the person who confirmed; that was written before it was
settled that a till identifies nobody.

A settlement procedure is a practice some businesses would want and this product does not offer —
see [concept](../overview/concept.md#an-opinionated-product).

## Confirming is an action with an owner

Pressing *received* moves money, so it is a right — held at the counter, because whoever is there in
the morning has to be able to take a delivery. What the record keeps is the point that accepted it,
not a person.

## Shipments that nobody received

Goods arrive, nobody confirms. The shipper has no revenue, the receiver has no stock, and the goods
are physically being sold. A list of outstanding shipments exists for this, and an unconfirmed
shipment is one of the conditions that block the [month close](../economics/month-close.md).

## Stock moves on receipt, not on dispatch

Dispatching changes no balance. The receipt deducts at the shipper and adds at the receiver in one
act, which follows from the goods in transit belonging to the shipper. Between the two the shipper's
balance overstates its shelf, and a shortage in transit stays there until an inventory count finds
it — see [movements](../stock/movements.md#a-shipment-does-not-touch-stock-the-receipt-does).

It also settles what used to be an open question about a shipment crossing a period. Leaving on the
30th and accepted on the 1st, it moves nothing in the old month and everything in the new one, so
cost and revenue never land in different months.
