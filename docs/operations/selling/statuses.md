---
title: Statuses
type: page
tags: [crew_system, operations, selling, statuses, cancellation]
sources: []
related: [_index.md, order.md, refunds.md, ../transfers/shipment-and-receipt.md, ../stock/movements.md, ../economics/variance.md, ../customers/cabinet.md, orders.md, ../transfers/requests.md, ../../web/sales.md]
updated: 2027-01-01
stable: false
---

# Statuses

## Of an order

```
open -> completed
  └──► cancelled      not a guest's order
```

| Type | Path |
|---|---|
| To stock | open → completed: the result is in stock |
| Shipment | open → completed: out of stock, and its shipment is ready |
| A guest's, of any type | open → completed: written paid, then handed over or shipped |

The screens call `open` **In progress** for an order of a guest or for a point. A completed one whose shipment has not ended stands in
[Shipments](../../web/sales.md#shipments), and in Completed after that; the order itself has no status for it. Payment is [not a status](order.md#payment). `assembled`, a step for
drinks waiting in a queue, was dropped 2026-12-30: two statuses are enough.

Statuses move forward only. Going back is a refund, or for an order to stock a
[cancellation](#cancellation). **Stock moves at completion** — see
[order](order.md#stock-moves-when-the-order-is-completed).

A request and a shipment have statuses of their own — see [requests](../transfers/requests.md#statuses) and
[shipments](../transfers/shipment-and-receipt.md#statuses). A request ends where its order begins, and a shipment begins where its
order is completed. Decided 2026-12-28.

## Cancellation

**An order to stock or for another point may be cancelled while it is open.** Nothing was taken from stock, so nothing returns;
its reserve is free. **A guest's order is never cancelled**: it is paid, so it is completed and [refunded](refunds.md). Decided
2026-12-30.

**An order to stock may be cancelled after it is completed too**, under the conditions of
[order](order.md#cancelling-a-completed-order-to-stock): it corrects a quantity typed wrong.

