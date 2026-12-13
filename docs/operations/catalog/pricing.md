---
title: Price
type: page
tags: [crew_system, operations, catalog, pricing, channels, snapshot]
sources: []
related: [_index.md, product.md, units.md, ../discounts/directory.md, ../transfers/shipment-and-receipt.md, ../economics/variance.md, ../economics/profit.md, ../access/visibility.md, ../_todo.md, ../selling/order.md, ../selling/_index.md, product-point-prices.md, ../discounts/_index.md, ../transfers/_index.md, ../points/capabilities.md, ../economics/month-close.md, ../economics/_index.md]
updated: 2026-09-19
stable: false
---

# Price

## A price per channel, at a point

A product is priced **at a point**, and separately **for each channel it is sold through**:

| Channel | Who pays it |
|---|---|
| Guest | The retail price at the counter |
| Business | The B2B price |
| Another point | What the receiving point pays for an internal shipment |

A kitchen selling croissants at 3.00 through its window and shipping them to a coffee shop at 1.20
is one product with two prices at one point, which is why a single price per point was not enough.

There is no organisation-wide price and no default to inherit. Adding a product to ten points means
ten prices, which is the deliberate cost of prices being a local decision — see
[concept](../overview/concept.md#an-opinionated-product).

## Priced by the base unit

The price is per base unit: per kilogram for loose beans, per piece for a bag or a croissant. A
packaged good is a product of its own measured in pieces, so nothing needs a selling unit, a typical
portion or a conversion at the till — see [units](units.md#packaging-makes-a-separate-product).

## A price is a decision, informed by the month report

What a cappuccino sells for is set by the street and by the café next door. What a kitchen ships at
is set by what the month report says it cost to bake. Neither is calculated by the system:
**the report informs the price and the owner sets it.**

The loop is: the month closes, the report shows what things actually cost, prices are revised, and
the next month shows whether the revision was right.

## What a sale snapshots

**The selling price, and nothing else.** The order is a commercial document: what was sold, to whom,
at what price. A later price change never moves what was already sold.

**Cost is not in the order at all.** The material cost of what was sold is calculated when the month
closes, by walking that month's stock movements, and the full cost of a period is the report's
business either way. Calculated at the close rather than snapshotted at the sale, it is also right
when a delivery was entered late — and by then it must have been, because a negative balance blocks
the close.

## There is no planned cost

An earlier design carried a fixed *planned cost* per product: internal shipments were priced from
it, and variance was measured against it. It was removed, because the channel price does both jobs.
The price at which a kitchen ships **is** the benchmark — fixed, revised from the month report, and
already a field that has to exist.

Removed with it: the versioning of a second value beside the price, a discount kind that resolved
to a rule instead of a number, a copy of cost inside every order line, and the requirement that
somebody maintain a full planned cost for every product at every point — which nobody was going to
do.

A **forecast** cost can still be calculated when the owner is deciding on a price. It is computed on
demand and stored nowhere. What exactly it includes — recipe materials at the current stock
valuation, or those plus labour and upkeep from the last closed month — is settled when the
economics of the point's own costs is written; see [_todo.md](../_todo.md).
