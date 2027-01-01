---
title: Order Types of a Point
type: page
tags: [crew_system, operations, points, orders]
sources: []
related: [_index.md, point.md, ../transfers/shipment-and-receipt.md, ../catalog/pricing.md, ../overview/scope.md, points.md, ../catalog/product.md, ../catalog/recipes.md, ../transfers/_index.md, ../selling/order.md, ../../web/organisation.md, ../selling/orders.md, ../supply/restocking.md, ../../web/sales.md, ../../web/stock.md]
updated: 2027-01-01
stable: false
---

# Order Types of a Point

A point is not typed. Its settings say which [orders](../selling/order.md#four-types) it works with. Decided
2026-12-27; it replaces four capabilities.

| Order type | Meaning |
|---|---|
| **On site** | A guest is served here |
| **Takeaway** | A guest takes it away |
| **Shipment** | It goes to another point, or to a guest by delivery |
| **To stock** | What is made goes into the point's stock |

A workshop usually has the last two, and may well have the first two if it has a window. A coffee shop has the
first two, shipment when it delivers or gives to a neighbour, and to stock when it makes its own syrup or sandwiches.

- **Changing them needs `points.edit`**, as the rest of a point does
- **Turning a type off** leaves the orders already made and refuses new ones; an open order is finished or
  cancelled first, and the refusal names it
- **Only a point with Shipment on can be asked for goods**: a [request](../transfers/requests.md) is offered to no other. Any point
  may ask and receive. Decided 2026-12-28; it replaces shipments that needed no setting

**All four are set** on the point's card and when a point is created. On site and Takeaway open the point's
[till](../../web/sales.md), each offered there when it is on, and so does Shipment for a delivery to a guest. Until the economics of
points is built, the [month report](../economics/costs.md#ingredients-in-the-month-report) does not show the profit of a point that
sells on site or to go. Shipment opens
the requests, the shipments and what is ordered in Sales too, and To stock the point's own orders in [Stock](../../web/stock.md#orders). A point with neither, as every point made before this, takes no
orders and shows no profit. Decided 2026-12-27, Shipment added 2026-12-28.

## Why not a type

An enumeration of `coffeeshop | kitchen | warehouse` breaks on the first kitchen with a window for
guests, and again on the first coffee shop that sends something to its neighbour. Exceptions of
exactly that shape are normal in a coffee business, so the enumeration would be edited more often
than it would be read.

Recorded among the shapes rejected in [scope](../overview/scope.md#shapes-considered-and-rejected).
