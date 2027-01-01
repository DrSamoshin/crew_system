---
title: Shipments
type: page
tags: [crew_system, operations, transfers, shipments, reserve, delivery]
sources: []
related: [_index.md, ../points/capabilities.md, ../catalog/pricing.md, ../catalog/product.md, ../stock/movements.md, ../economics/profit.md, ../economics/month-close.md, ../access/rights-and-roles.md, ../organisation/tenancy.md, ../_todo.md, ../selling/statuses.md, ../selling/_index.md, ../points/point.md, ../points/_index.md, ../economics/variance.md, ../stock/_index.md, requests.md, shipments.md, ../stock/balances.md, ../stock/inventory.md, ../economics/costs.md, ../overview/concept.md, ../selling/order.md, ../../web/stock.md, ../../web/sales.md]
updated: 2027-01-01
stable: false
---

# Shipments

**A shipment is how the goods of an order get to the customer**: another point, or a guest. It belongs to an
[order](../selling/order.md#four-types) of the type Shipment, one to one, and follows the goods only: the order has already been
completed, paid and taken out of stock. There is no shipment without an order. Decided 2026-12-28.

A point ships only to points of **its own organisation** — see [tenancy](../organisation/tenancy.md).
Any point with [Shipment](../points/capabilities.md) on may ship: a kitchen to a coffee shop, a coffee shop to its neighbour,
and back.

## Statuses

```
ready ──► on the way ──► received
  └──────────┼─────────► cancelled
             └─────────► not accepted (a guest's)
```

| Status | Meaning |
|---|---|
| **Ready** | Made with the completing of the order, collected and waiting to be taken |
| **On the way** | Taken by whoever carries it |
| **Received** | Accepted by the point, or delivered to the guest |
| **Cancelled** | It will not go, or the van came back |
| **Not accepted** | A guest did not take the delivery: was not there, or refused it or a part of it |

- **It holds exactly what the order holds** and its lines are never changed
- **It moves no money.** Whatever happens to it, the order stays income until a
  [refund](../selling/refunds.md#any-completed-order-whole-or-in-part) is made
- **Cancelled or not accepted, it may be made again** from the same completed order, with what was not refunded; or the
  order is refunded, and the goods come back into stock or are lost
- **The goods are out of the sender's stock** from the completing of the order, also while they are still on its shelf
- **"On the way" may be skipped**: a box handed over the counter is received at once

## What a receipt does

Somebody at the receiving point confirms the quantity of every line, and may lower it, down to nothing. In that one act:

1. The accepted quantity enters the receiver's stock at the sum the order was completed at: the
   [internal price](../catalog/pricing.md#the-internal-price-travels-with-the-goods), or the cost when there was none
2. For what is missing the system writes a [refund](../selling/refunds.md#accepted-fewer-than-sent)

A croissant with materials of 1.20 and an internal price of 2.00 brings the workshop 0.80 on the day the order is completed,
and costs the coffee shop 2.00 when it is accepted.

The receiver sees what it pays when receiving, per line and in total, and it follows the quantities received. After it both
points see the same sum, and neither sees the sender's cost or profit there: that is in the month report. Decided
2026-12-27.

## A shortage is the sender's

Twenty left and nineteen were accepted. The coffee shop pays for nineteen; the twentieth is refunded and lost to the sender.
What happens after the receipt is the receiver's.

The accepted quantity is never above what was sent.

**There is no dispute procedure.** Both quantities stay on the shipment, and are seen on it and on its request by both
points, so a point that is short every week is
seen within a month — see [concept](../overview/concept.md#an-opinionated-product).

## Goods going back

A return from a coffee shop to the workshop is an order and a shipment the other way, at the figure the goods cost the
coffee shop. The workshop's profit on them stays with it, and the goods come back at that higher cost. Decided
2026-12-27.

## Shipments nobody received

Goods arrive, nobody confirms: the receiver has no stock, and the goods are being sold. So a shipment **on the way is shown
first to both points**, with the days it has been waiting. An unconfirmed shipment will block the
[month close](../economics/month-close.md) once it exists.

## The van is a cost of the workshop

Transport between points is an ordinary monthly [cost](../economics/costs.md) of the point that sends, and is
not on a shipment. Decided 2026-12-26.

## Delivery to a guest

Decided 2026-12-27: in the first release of stock, before guests' orders at a counter.

**It is an order of the type Shipment whose customer is a guest**: a cake, a bag of beans, a cappuccino. Anything with an
external price at the point is delivered. Changed 2026-12-30, was: only what is kept in stock.

- **The guest**: a name, a telephone, an address and a comment. Typed in; no account is needed. They are corrected until the
  shipment leaves
- **The price of a line is the external price at the sending point**, kept on the line when it is added. A product with
  no external price there is not offered
- **The delivery price** is typed for each delivery and may be zero. It is income of the sending point; what the
  courier costs is an ordinary cost
- **It is paid when the order is written**, as [every guest's order](../selling/order.md#a-guest-pays-first): nothing unpaid leaves,
  and nobody pays the courier. Its shipment appears when the order is completed. Decided 2026-12-30; it replaces paying at
  completion
- **It is delivered whole or not at all.** The sending point marks it received, shown as "Delivered"
- **A guest who did not take it** closes the shipment as not accepted. What next is arranged with the guest: it is brought
  again, or money is given back and a [refund](../selling/refunds.md#any-completed-order-whole-or-in-part) is made. Until then
  the income stands. Decided 2026-12-28

## Rights

`sales.edit` at the sending point completes the order that makes the shipment, sends it, marks a guest's as delivered or not accepted, and cancels; `stock.edit` at the
receiving point accepts. Decided 2027-01-01, was: `stock.edit` at both, and either right for a guest's. The sender sees it with `sales.view` in
[Sales](../../web/sales.md#shipments), the receiver with `stock.view` in [Stock](../../web/stock.md#shipments). Costs, internal prices and sums between points need `prices.view`; what a guest
pays is seen by whoever sees the delivery.
