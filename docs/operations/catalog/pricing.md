---
title: Price
type: page
tags: [crew_system, operations, catalog, pricing, channels, snapshot]
sources: []
related: [_index.md, product.md, units.md, ../discounts/directory.md, ../transfers/shipment-and-receipt.md, ../economics/variance.md, ../economics/profit.md, ../access/visibility.md, ../_todo.md, ../selling/order.md, ../selling/_index.md, product-point-prices.md, ../discounts/_index.md, ../transfers/_index.md, ../points/capabilities.md, ../economics/month-close.md, ../economics/_index.md, ../stock/stock-movements.md, ../stock/movements.md]
updated: 2026-12-27
stable: false
---

# Price

## Three figures of one thing

Decided 2026-12-27. What a workshop bakes has three figures, and they are never mixed:

| Figure | What it is | Example |
|---|---|---|
| **Material cost** | Calculated: what its ingredients cost, packaging included | 1.20 |
| **Production price** | Set by hand: what the point that makes it ships it at. Its profit is inside | 2.00 |
| **Sale price** | Set by hand: what a guest pays | 4.50 |

Beside a production price and a sale price the screen shows the current material cost and the markup in
percent. The markup is information: a price is a ready figure, not a percentage. Decided 2026-12-26.

## Prices belong to a point

- **The sale price** is set at each point that sells: two coffee shops on different streets may ask
  differently
- **The production price** is set at the point that makes the thing, and is one for everybody it ships to

There is no organisation-wide price and no default to inherit. A price is a decision about a local
market — see [concept](../overview/concept.md#an-opinionated-product).

## The production price travels with the goods

- **When an order to stock is completed**, the batch takes both figures: its material cost and the
  production price of that moment. A later change of the price does not touch goods already made
- **While the goods are at the workshop they are valued at material cost.** What is lost there is lost at
  cost
- **When a coffee shop accepts them**, the production price becomes what they cost the coffee shop, and
  the difference is the workshop's profit — see [shipments](../transfers/shipment-and-receipt.md#what-a-receipt-does)
- **From then on they are ordinary stock**: shipped to another coffee shop they go at that same figure,
  with no second markup and no profit

**What was bought ships at what it cost.** Flour sent by a workshop to a coffee shop carries no markup,
and neither does something made at a point with no production price.

## Set by the base unit of the card

A price is per kilogram, litre or piece — see [units](units.md). A packaged good is a card of its own
measured in pieces, so nothing needs a selling unit or a conversion at the till.

## A price is a decision, informed by the month report

What a cappuccino sells for is set by the street and by the café next door. What a kitchen ships at
is set by what the month report says it cost to bake. Neither is calculated by the system:
**the report informs the price and the owner sets it.**

## What a sale keeps

**The selling price** on the line: what was sold, to whom, at what price. A later price change never
moves what was already sold. The material cost is on the stock movement the sale caused, not on the
line — see [stock_movements](../stock/stock-movements.md#a-movement-knows-its-amount).

## There is no planned cost

An earlier design carried a fixed *planned cost* per product beside the price. It was removed, because
the production price does both jobs: it is fixed, revised from the month report, and has to exist
anyway — see [variance](../economics/variance.md).
