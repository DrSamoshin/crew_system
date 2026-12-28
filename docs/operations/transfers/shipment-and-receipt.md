---
title: Shipments
type: page
tags: [crew_system, operations, transfers, shipments, reserve, delivery]
sources: []
related: [_index.md, ../points/capabilities.md, ../catalog/pricing.md, ../catalog/product.md, ../stock/movements.md, ../economics/profit.md, ../economics/month-close.md, ../access/rights-and-roles.md, ../organisation/tenancy.md, ../_todo.md, ../selling/statuses.md, ../selling/_index.md, ../points/point.md, ../points/_index.md, ../economics/variance.md, ../stock/_index.md, requests.md, shipments.md, ../stock/balances.md, ../stock/inventory.md, ../economics/costs.md, ../overview/concept.md, ../selling/order.md, ../../web/stock.md]
updated: 2026-12-27
stable: false
---

# Shipments

**A shipment moves goods out of a point's stock** — to another point's stock, or to a guest. It is work
between stocks and says nothing about how the goods were made. Decided 2026-12-27.

A point ships only to points of **its own organisation** — see [tenancy](../organisation/tenancy.md).
Any point may ship: a kitchen to a coffee shop, a coffee shop to its neighbour, and back.

## Statuses

```
ready ──► on the way ──► received
  └──────────┼─────────► cancelled
             └─────────► not accepted (a guest's)
```

| Status | Meaning |
|---|---|
| **Ready** | Collected and waiting to be taken. The goods are [reserved](../stock/balances.md#on-hand-reserved-available) in the sender's stock |
| **On the way** | Taken by whoever carries it. Still the sender's, still reserved |
| **Received** | Accepted by the point, or delivered to the guest. Stock moves now |
| **Cancelled** | The goods stay with the sender and the reserve is gone. A van that came back from a point is this too |
| **Not accepted** | A guest did not take the delivery: was not there, or refused it or a part of it. The goods stay with the sender, the reserve is gone, nothing is income |

- **It comes from an [order for a request](../selling/order.md#an-order-for-a-request), from a request, or from neither.** From an
  order it holds exactly what the order holds and its lines never change. From a request, at a point that makes nothing, it is
  filled with what was asked as far as it is available and may be changed. Decided 2026-12-28
- **Other lines change while it is ready**, and not after it left; those of a [paid delivery](#delivery-to-a-guest) never do
- **No line is above what is available**
- **The place to collect from is not a stock of its own.** Being ready is a status; a second stock would need
  movements into it and counts of its own
- **"On the way" may be skipped**: a box handed over the counter is received at once

## What a receipt does

Somebody at the receiving point confirms the quantity of every line, and may lower it. In that one act:

1. The accepted quantity leaves the sender's batches, oldest first
2. It enters the receiver's stock at the **internal price** of those batches, or at their cost when they
   have none — see [pricing](../catalog/pricing.md#the-internal-price-travels-with-the-goods)
3. **The difference is the sender's profit**, on the day of the receipt
4. The request, when there is one, is done

A croissant with materials of 1.20 and an internal price of 2.00 brings the workshop 0.80 and costs the coffee
shop 2.00. **Profit is counted when the goods are accepted and not when they are made**: croissants nobody took
have earned nothing. Decided 2026-12-27.

Until the receipt a shipment shows what the receiver will pay: the internal price, or the cost where a batch has none,
by today's batches; the receipt settles it. It is shown when receiving, per line and in total, and follows the quantities
received. After it both points see the sum the receipt settled, and neither sees the sender's cost or profit there:
that is in the month report. Decided 2026-12-27.

## A shortage is the sender's

Twenty left and nineteen were accepted. The sum is for nineteen; the twentieth returns from the reserve to the
sender's balance, where the next [count](../stock/inventory.md) finds it missing. Goods on the way belong to
whoever sent them; what happens after the receipt is the receiver's.

The accepted quantity is never above what was sent. When nothing arrived, the sender cancels the shipment.

**There is no dispute procedure.** Both quantities stay on the shipment, and are seen on it and on its request by both
points, so a point that is short every week is
seen within a month — see [concept](../overview/concept.md#an-opinionated-product).

## Goods going back

A return from a coffee shop to the workshop is a shipment the other way, at the figure the goods cost the
coffee shop. The workshop's profit on them stays with it, and the goods come back at that higher cost. Decided
2026-12-27.

## Shipments nobody received

Goods arrive, nobody confirms: the sender has no profit, the receiver has no stock, and the goods are being
sold. So a shipment **on the way is shown first to both points**, with the days it has been waiting. An
unconfirmed shipment will block the [month close](../economics/month-close.md) once it exists.

## The van is a cost of the workshop

Transport between points is an ordinary monthly [cost](../economics/costs.md) of the point that sends, and is
not on a shipment. Decided 2026-12-26.

## Delivery to a guest

Decided 2026-12-27: in the first release of stock, before guests' orders at a counter.

**It is a shipment whose recipient is a guest**: a cake, a bag of beans, a box of croissants. Only what is kept
in stock is delivered this way; a cappuccino, which is made when it is sold, waits for guests' orders.

- **The guest**: a name, a telephone, an address and a comment. Typed in; no account is needed
- **The price of a line is the external price at the sending point**, kept on the line when it is added. A product with
  no external price there is not offered
- **The delivery price** is typed for each delivery and may be zero. It is income of the sending point; what the
  courier costs is an ordinary cost
- **It is paid before it leaves, always**: a delivery cannot go on the way until the way it was paid is
  recorded, and nobody pays the courier. Confirmed 2026-12-27
- **The sending point marks it received**, shown as "Delivered". The goods then leave stock at cost, and the
  lines with the delivery price become the point's income on that day
- **A paid delivery keeps its lines and its prices**, the delivery price included, so what is paid is always what is
  brought. The name, the telephone, the address and the comment are corrected until it leaves. Anything more is a new
  delivery or request. Decided 2026-12-28
- **It is delivered whole or not at all.** One made from a guest's request holds all of it: made fewer cakes than
  were paid for, the order waits for the rest, or the point declines the request, gives the money back and writes a new one for fewer. Decided 2026-12-28
- **A guest who did not take it closes it as not accepted**, and its request with it. Nothing goes on by itself after
  that: money given back, another day or something else is arranged with the guest by hand, and whatever is brought
  again is a new delivery. Decided 2026-12-28
- **Cancelling** is for a delivery that will not go, before it leaves. Its request stays accepted and paid; the
  delivery is made again from the same order, or the request is declined. Money is given back outside the system: it was never counted as income

## Rights

`stock.edit` at the sending point makes, sends and cancels; `stock.edit` at the receiving point accepts. Both see
the shipment with `stock.view`. Costs, internal prices and sums between points need `prices.view`; what a guest
pays is seen by whoever sees the delivery.
