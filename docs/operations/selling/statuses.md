---
title: Statuses
type: page
tags: [crew_system, operations, selling, statuses, cancellation]
sources: []
related: [_index.md, order.md, refunds.md, ../transfers/shipment-and-receipt.md, ../stock/movements.md, ../economics/variance.md, ../customers/cabinet.md, orders.md]
updated: 2026-09-20
stable: false
---

# Statuses

## One chain, walked forward

```
open -> assembled -> dispatched -> completed
                                   cancelled
```

Five states, and one terminal name. What completion *is* differs by counterparty — a cup handed
over, a delivery signed for, a receipt confirmed at another point — but nothing treats those three
differently once they have happened, so they are one status rather than three words for one row.

An order walks only the steps that apply to it, and **which apply is derived from the counterparty
and from whether the goods travel** — not chosen by hand.

| Kind | Path |
|---|---|
| A guest at the counter | open → completed |
| A guest waiting in a queue | open → assembled → completed |
| A business collecting | open → assembled → completed |
| A business receiving a delivery | open → assembled → dispatched → completed |
| Another point | open → assembled → dispatched → completed, at the receipt |

Statuses move forward only. Going back is a refund, not a transition.

## An internal order stays open until the goods exist

A coffee shop orders twenty croissants; the order sits open at the kitchen until they are baked and
in stock, and only then is anything dispatched. That is what keeps a kitchen out of a negative
balance without reserving anything — the workflow does the job a lock would otherwise do.

It is also where the planned volume comes from: the internal orders for a period are the kitchen's
production plan, declared by the points that will sell the result — see
[variance](../economics/variance.md#where-the-planned-volume-comes-from).

## Receipt is the end of an internal order

Confirming the quantity transfers ownership, recognises the shipper's revenue and moves the stock,
all at once — see [shipment-and-receipt](../transfers/shipment-and-receipt.md).

## Cancellation stops only at the first step

**An order may be cancelled while it is open, and not afterwards.** Cancelling returns whatever the
order deducted, because nothing was made.

Once it is assembled the goods exist — the drink is poured, the croissants are boxed — and undoing
it is a [refund](refunds.md) rather than a cancellation. The two differ in exactly that: a
cancellation returns stock because nothing was produced, a refund does not unless the goods came
back.

Cancellation matters here in a way it did not in the legacy system, which had the status and never
set it: a kitchen that cannot fill a point's order has to be able to say so.
