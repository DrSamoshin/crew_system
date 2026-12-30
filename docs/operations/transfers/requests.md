---
title: Requests
type: page
tags: [crew_system, operations, transfers, requests, plan]
sources: []
related: [_index.md, shipment-and-receipt.md, shipments.md, ../selling/order.md, ../stock/balances.md, ../economics/variance.md, ../access/rights-and-roles.md, ../_todo.md, ../selling/statuses.md, ../../web/stock.md, ../supply/restocking.md]
updated: 2026-12-30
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

- **Accepting opens the order** with what was asked, of the type Shipment, to whoever asked; the order is then changed as
  any other. A product without a recipe that is not all available does not stop it: the order says what is
  [missing](../selling/order.md#an-open-order). Decided 2026-12-28
- **One request, one order.** What is still needed is asked again. If its open order was cancelled, the request is still
  accepted and may get a new order, or be declined
- **What was asked stays as it was asked.** Asked for 30, sent 25: both are seen
- **How far it has got is read from its order and shipment** and is not a status of the request: being made, ready, on the
  way, received, not accepted

## Made from a restock request

Whoever [decides restocking](../supply/restocking.md#deciding) may take a line from another point: that makes an ordinary request here,
asked by the point that needs the goods. The asking point does not change it, only cancels it while it is new; declined or cancelled, its
lines wait for another decision. Decided 2026-12-29.

## A guest's request

A guest's request is for delivery. It carries a name, a telephone, an address, the external prices of the lines
and the delivery price — see [delivery](shipment-and-receipt.md#delivery-to-a-guest). They pass to the order.

**It may be paid at once or when it is accepted.** Its order is [written paid](../selling/order.md#a-guest-pays-first): a request
paid earlier passes its method and its day on, and for an unpaid one the method is asked on accepting. A request is changed,
declined and cancelled freely while it is new and unpaid. **A paid one is not**: it is accepted, and what goes wrong is a
[refund](../selling/refunds.md) of its order. Decided 2026-12-30; it replaces a request that is never paid.

A member of staff writes it down, from a telephone call or at the counter, with `sales.edit` at the asked point. A guest who
asks by themselves, from a telephone, comes later with paying online.

## What a point has to make

The plan of a workshop is calculated, not entered: **the sum of what is to make in its open
[orders](../selling/order.md#an-open-order)**, for every product and the day it is needed. Decided 2026-12-28.

Two coffee shops asked for 55 croissants, ten were on the shelf and are reserved in the first order: make 45. The plan shows
which order each part comes from, so the baker bakes 45 at once and completes the orders one by one. It opens the orders and
starts none. What is [missing](../selling/order.md#an-open-order) of a product without a recipe is shown as missing, not as to make: it
has to be bought.

This is also where a month's planned volume comes from — see
[variance](../economics/variance.md#where-the-planned-volume-comes-from).
