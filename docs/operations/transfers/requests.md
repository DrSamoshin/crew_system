---
title: Requests
type: page
tags: [crew_system, operations, transfers, requests, plan]
sources: []
related: [_index.md, shipment-and-receipt.md, shipments.md, ../selling/order.md, ../stock/balances.md, ../economics/variance.md, ../access/rights-and-roles.md, ../_todo.md, ../selling/statuses.md, ../../web/stock.md, ../supply/restocking.md, ../../web/sales.md, ../selling/order-transactions.md]
updated: 2027-01-02
stable: false
---

# Requests

**A request says what somebody wants.** A coffee shop would like thirty croissants for tomorrow, a guest would like a cake. It
is there to help whoever writes the [order](../selling/order.md): it moves nothing and reserves nothing. Only a guest's may be paid for.
Decided 2026-12-28.

## What it holds

- **Who asks — the customer**: a point of the same organisation, or a guest
- **Which point is asked**, for which day, and a comment
- **Lines**: a product kept in stock and a quantity

A point asks any other open point of its organisation that has [Shipment](../points/capabilities.md) among its order types, a
coffee shop included.

## Statuses

```
new ──► accepted
  ├───► declined
  └───► cancelled
```

| Status | Meaning | Who sets it |
|---|---|---|
| **New** | Asked. The customer's side may still change it | The asking point; for a guest, whoever wrote it down |
| **Accepted** | It became an [order](../selling/order.md#from-a-request-or-without-one), and everything further happens there. It is not changed any more | The asked point |
| **Declined** | It will not be done, with a reason when there is one. An accepted one too, once its order was cancelled | The asked point |
| **Cancelled** | Not needed any more | The asking side, while it is new |

- **A request becomes accepted together with its order and not before.** Accepting opens an order filled in with what was asked, of the type Shipment, to whoever asked. Whoever
  accepts may add, take away and replace products there, and then writes the order. Left without writing it, the request is still new. A product without a recipe that
  is not all available does not stop it: the order says what is [missing](../selling/order.md#an-open-order). Decided 2027-01-01, was: accepting wrote the order at once
- **They stay tied**: the order names its request and shows what was asked, and the request shows what is in the order and how far it has got, to both points
- **One request, one order.** What is still needed is asked again. If its open order was cancelled, the request is still
  accepted and may get a new order, or be declined
- **What was asked stays as it was asked.** Asked for 30, sent 25: both are seen
- **How far it has got is read from its order and shipment** and is not a status of the request: being made, ready, on the
  way, received, not accepted

## Where it is seen

**The asked point finds it in [Sales](../../web/sales.md#requests), the asking one in [Stock](../../web/stock.md#requests)**: for whoever does the work it does not matter
who asked, and the way is the same for a guest and for a point. A request is written apart from orders and may never become one. Decided 2027-01-01.

**While a request is new, the side that wrote it may change or cancel it**, and the side that is asked may not: it accepts or declines. Decided 2027-01-01.

Accepting and declining need `sales.edit` at the asked point; asking, changing and cancelling one's own need `stock.edit` at the asking point.

## Made from a restock request

Whoever [decides restocking](../supply/restocking.md#deciding) may take a line from another point: that makes an ordinary request here,
asked by the point that needs the goods. The asking point does not change it, only cancels it while it is new; declined or cancelled, its
lines wait for another decision, and so they do when its order is refunded whole without having been received — see
[deciding](../supply/restocking.md#deciding). Decided 2026-12-29, the refund 2027-01-02.

## A guest's request

A guest's request is for delivery. It carries a name, a telephone, an address, the external prices of the lines
and the delivery price — see [delivery](shipment-and-receipt.md#delivery-to-a-guest). They pass to the order.

**It may be paid at once or when it is accepted.** Its order is [written paid](../selling/order.md#a-guest-pays-first): a request
paid earlier has its [payment](../selling/order-transactions.md) already, which then belongs to the order too, and for an unpaid one the method is asked when the order is written, for what is in the order. A request is changed,
declined and cancelled freely while it is new and unpaid. **A paid one is not**: it is accepted, and what goes wrong is a
[refund](../selling/refunds.md) of its order. Decided 2026-12-30; it replaces a request that is never paid.

**A paid one becomes an order as it is**: its products, quantities and prices are not changed, and what the guest wants besides is an order of its own. In the order by an unpaid one a product
that was asked for keeps the price of the request in any quantity, and an added one has the price of the day. Decided 2027-01-01.

**A guest asks by themselves**, from a telephone, with paying online, or in another way that is still to be decided. It is not built yet, and nothing of this section is built before it. Staff
write no requests for guests, neither from a telephone call nor at the counter: whoever is at the counter pays, and that is an [order without a
request](../selling/order.md#from-a-request-or-without-one). Decided 2027-01-01, was: a member of staff wrote it down.

**None written by staff is left**: on 2027-01-01 production held no request at all, of a guest or of a point, and no shipment or open order either. Nobody writes one for a guest before the
change is deployed, and nothing is built for them.

## What is ordered from a point

**The sum of what its open [orders](../selling/order.md#an-open-order) hold for guests and for other points**, for every product and the day it is needed. It is calculated, not entered.
Decided 2026-12-28.

Two coffee shops asked for 30 and 25 croissants: ordered 55, with the orders they are in. The baker looks at the shelf, decides how many to bake, bakes them at once and completes the orders one
by one. The list does not say how many to make, and orders to stock are not in it: a baker may be baking to stock for these very orders, and they would be counted twice. Decided
2027-01-01, was: what is left to make after what is in stock, orders to stock included.

This is also where a month's planned volume comes from — see
[variance](../economics/variance.md#where-the-planned-volume-comes-from).
