---
title: Requests
type: page
tags: [crew_system, operations, transfers, requests, plan]
sources: []
related: [_index.md, shipment-and-receipt.md, shipments.md, ../selling/order.md, ../stock/balances.md, ../economics/variance.md, ../access/rights-and-roles.md, ../_todo.md, ../selling/statuses.md, ../../web/stock.md]
updated: 2026-12-27
stable: false
---

# Requests

**A request asks a point for goods.** A coffee shop asks the workshop for thirty croissants for tomorrow, or a
guest asks for a cake. It promises nothing until the point accepts it. Decided 2026-12-27.

## What it holds

- **Who asks — the customer**: a point of the same organisation, or a guest
- **Which point is asked**, for which day, and a comment
- **Lines**: a product kept in stock and a quantity

A point asks any other open point of its organisation, a coffee shop included.

## Statuses

```
new ──► accepted ──► done
  │        ├──► declined
  │        └──► not accepted (a guest's)
  ├──► declined
  └──► cancelled
```

| Status | Meaning | Who sets it |
|---|---|---|
| **New** | Asked. The customer's side may still change it | The asking point; for a guest, whoever wrote it down |
| **Accepted** | The point takes it into work. It is not changed any more | The asked point |
| **Done** | Its shipment was accepted or delivered | The system |
| **Declined** | It will not be done, with a reason when there is one. An accepted one too, while it has no open shipment; its open order is cancelled with it | The asked point |
| **Not accepted** | The guest did not take the delivery. It is closed and goes back to no plan | The system, with the [delivery](shipment-and-receipt.md#delivery-to-a-guest) |
| **Cancelled** | Not needed any more | The asking side, while it is new |

**What was asked stays as it was asked.** The order and its shipment hold what is really sent, and may have more, less or
other lines. Asked for 30, sent 25: both are seen.

**One request, one [order](../selling/order.md#an-order-for-a-request), one shipment.** Accepting it opens the order. At a
point that does not work [to stock](../points/capabilities.md) there is nothing to make and no order: a shipment is made from the
request, with what the point sends. Decided 2026-12-28. There are no partial shipments: when 25 came of 30, the request is done, and
what is still needed is asked again.

## A guest's request

A guest's request is for delivery. It carries a name, a telephone, an address, the external prices of the lines
and the delivery price — see [delivery](shipment-and-receipt.md#delivery-to-a-guest).

**It is written down and paid at the point that is asked**, with `stock.edit` there. Decided 2026-12-27.

**It is accepted only when it is paid.** Until then it is new and goes nowhere: neither into the plan nor to
a baker. Whoever took the money records how it was paid. Decided 2026-12-27.

**A paid request is neither changed nor cancelled.** Whatever the guest wants besides is a request of its own, with its
own sum and payment, so what is paid is always what was asked. Until it is paid it is changed and cancelled as any
new one. Declining stays with the point, when it cannot do what was asked; the money is then given back outside the
system. Decided 2026-12-28.

In the first release a member of staff writes it down, from a telephone call or at the counter. A guest who asks
by themselves, from a telephone, comes later with paying online. A request for a coffee before walking up to
the counter comes with guests' orders: paid, it becomes an order and not a shipment.

## What a point has to make

The plan of a workshop is calculated, not entered: **the sum of what is to make in its open
[orders](../selling/order.md#an-order-for-a-request)**, for every product and the day it is needed. Decided 2026-12-28.

Two coffee shops asked for 55 croissants, ten were on the shelf and are reserved in the first order: make 45. The plan shows
which order each part comes from, so the baker bakes 45 at once and completes the orders one by one. It opens the orders and
starts none. A product with no recipe that is not all in stock is shown as missing: it has to be bought.

This is also where a month's planned volume comes from — see
[variance](../economics/variance.md#where-the-planned-volume-comes-from).
