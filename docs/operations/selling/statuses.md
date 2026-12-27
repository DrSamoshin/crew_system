---
title: Statuses
type: page
tags: [crew_system, operations, selling, statuses, cancellation]
sources: []
related: [_index.md, order.md, refunds.md, ../transfers/shipment-and-receipt.md, ../stock/movements.md, ../economics/variance.md, ../customers/cabinet.md, orders.md, ../transfers/requests.md]
updated: 2026-12-27
stable: false
---

# Statuses

## Of an order

```
open -> assembled -> completed
  └──► cancelled
```

| Type | Path |
|---|---|
| To stock | open → completed: the result is in stock |
| A guest at the counter | open → completed |
| A guest waiting in a queue | open → assembled → completed |

Statuses move forward only. Going back is a refund, or for an order to stock a
[cancellation](#cancellation). **Stock moves at completion** — see
[order](order.md#stock-moves-when-the-order-is-completed).

A request and a shipment have statuses of their own — see [requests](../transfers/requests.md#statuses) and
[shipments](../transfers/shipment-and-receipt.md#statuses). An order waits for neither: an order to stock ends
when the goods are in stock, and what is sent from there is another matter. Decided 2026-12-27.

## Cancellation

**A guest's order may be cancelled while it is open, and not afterwards.** Nothing was taken from stock, so
nothing returns.

**An order to stock may be cancelled after it is completed too**, under the conditions of
[order](order.md#cancelling-a-completed-order-to-stock): it corrects a quantity typed wrong.

Once a guest's order is assembled the goods exist — the drink is poured — and undoing it is a
[refund](refunds.md) after it is completed.
