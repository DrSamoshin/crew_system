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
| **Declined** | It will not be done, with a reason when there is one. An accepted one too, while it has no open shipment | The asked point |
| **Not accepted** | The guest did not take the delivery. It is closed and goes back to no plan | The system, with the [delivery](shipment-and-receipt.md#delivery-to-a-guest) |
| **Cancelled** | Not needed any more | The asking side, while it is new |

**What was asked stays as it was asked.** The shipment holds what is really sent, and may have more, less or
other lines. Asked for 30, sent 25: both are seen.

**One request, one shipment.** There are no partial shipments: when 25 came of 30, the request is done, and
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

The plan of a workshop is calculated, not entered. For every product and day:

```
to make = accepted requests with no shipment yet  −  available in stock
```

Seventy asked by three coffee shops and ten available: make sixty. The plan shows what comes from which
request, and starts an [order to stock](../selling/order.md#an-order-to-stock) with these quantities; they can
be changed. **One order may cover many requests**, and is tied to none of them. A product with no recipe is
shown as missing: it has to be bought.

**When the order is completed, the system offers the shipments**: one for each accepted request that has no shipment,
holds a product of this order and is needed by the day of the order or earlier. All of its lines are filled from what is
available, those the order did not make included. When goods are short, the request needed earlier is filled first, and of
two for one day the one accepted earlier. Decided 2026-12-27. **A guest's request is offered only when all of it is
available**; until then it is left out, stays accepted, and the goods go to the next request that can be filled. Decided
2026-12-28. Making them reserves the goods.

This is also where a month's planned volume comes from — see
[variance](../economics/variance.md#where-the-planned-volume-comes-from).
