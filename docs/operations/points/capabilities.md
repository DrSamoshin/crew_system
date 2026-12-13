---
title: Capabilities
type: page
tags: [crew_system, operations, points, capabilities]
sources: []
related: [_index.md, point.md, ../transfers/shipment-and-receipt.md, ../catalog/pricing.md, ../overview/scope.md, points.md, ../catalog/product.md, ../catalog/recipes.md, ../transfers/_index.md]
updated: 2026-09-19
stable: false
---

# Capabilities

A point is not typed. It is granted what it may do:

| Capability | Meaning |
|---|---|
| Sell to guests | The retail counter |
| Sell to businesses | B2B, at its own discount |
| Ship to other points | Internal shipment, at the point's price for that channel |
| Produce by recipe | Turning ingredients into products |

A coffee shop usually has the first and the fourth — a cappuccino is production by recipe. A kitchen
has the third and the fourth, and may well have the first if it has a window. A coffee shop may ship
a bag of beans to the coffee shop down the road without becoming a different kind of point.

## Why not a type

An enumeration of `coffeeshop | kitchen | warehouse` breaks on the first kitchen with a window for
guests, and again on the first coffee shop that sends something to its neighbour. Exceptions of
exactly that shape are normal in a coffee business, so the enumeration would be edited more often
than it would be read.

Recorded among the shapes rejected in [scope](../overview/scope.md#shapes-considered-and-rejected).
