---
title: Order Types of a Point
type: page
tags: [crew_system, operations, points, orders]
sources: []
related: [_index.md, point.md, ../transfers/shipment-and-receipt.md, ../catalog/pricing.md, ../overview/scope.md, points.md, ../catalog/product.md, ../catalog/recipes.md, ../transfers/_index.md, ../selling/order.md, ../../web/organisation.md, ../selling/orders.md]
updated: 2026-12-27
stable: false
---

# Order Types of a Point

A point is not typed. Its settings say which [orders](../selling/order.md#three-types) it works with. Decided
2026-12-27; it replaces four capabilities.

| Order type | Meaning |
|---|---|
| **On site** | A guest is served here |
| **Takeaway** | A guest takes it away |
| **To stock** | What is made goes into the point's stock |

A workshop usually has only the third, and may well have the first two if it has a window. A coffee shop has the
first two, and the third when it makes its own syrup or sandwiches.

- **Changing them needs `points.edit`**, as the rest of a point does
- **Turning a type off** leaves the orders already made and refuses new ones; an open order is finished or
  cancelled first
- **Requests, shipments and deliveries need no setting.** Every point has a stock, and whatever lies there may be
  sent to another point or to a guest

On site and takeaway are offered once guests' orders are built.

## Why not a type

An enumeration of `coffeeshop | kitchen | warehouse` breaks on the first kitchen with a window for
guests, and again on the first coffee shop that sends something to its neighbour. Exceptions of
exactly that shape are normal in a coffee business, so the enumeration would be edited more often
than it would be read.

Recorded among the shapes rejected in [scope](../overview/scope.md#shapes-considered-and-rejected).
