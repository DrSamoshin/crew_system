---
title: Consumables
type: page
tags: [crew_system, operations, catalog, consumables, packaging, orders]
sources: []
related: [_index.md, product.md, products.md, recipes.md, ../selling/order.md, ../stock/movements.md, ../stock/stock-movements.md, ../economics/costs.md, ../schema.md, ../../web/catalogue.md, ../../web/sales.md]
updated: 2026-12-30
stable: false
---

# Consumables

**What an order uses up without being part of the product**: a cup, a lid, a box, a bag, a napkin. A cappuccino drunk here needs
none of the paper; the same cappuccino to go needs a cup and a lid. Decided 2026-12-30.

## A mark of its own

A consumable is a [card](product.md#three-marks) with the mark Consumable, and never an ingredient or a product at once. It has a
category and a unit, and **lives in stock as an ingredient does**: supplies, balances, counts, limits and restocking, requests
and shipments between points. It has no recipe, stands in no recipe, is not [converted](../stock/conversion.md) and has no
prices of its own beside what it was bought at.

## What goes with a product is said on its card

**For each type of order, which consumables and how many.** Anything with the mark Product may have them, with a recipe or
without: a bought brownie has no recipe and still needs a box to go.

| Cappuccino 180 ml | On site | Takeaway | Delivery | To stock |
|---|---|---|---|---|
| Paper cup, 250 ml | — | 1 | 1 | — |
| Lid, 80 mm | — | 1 | 1 | — |
| Napkin | 1 | 1 | — | — |

- **For one piece** of a product counted in pieces; for one line of an order when it is sold by weight or volume, since a bag
  holds 200 g as well as 300 g
- **Delivery** is an order of the type Shipment for a guest
- **To stock** is what a workshop packs its goods in: it goes with **everything that is made** by an order to stock or by an order for
  another point. Goods such an order takes from the shelf were packed when they were made and take none again. Decided 2026-12-30
- What a courier needs on the road is not here: it is a [cost](../economics/costs.md) of the month
- **Changed with `catalog.edit`**, and a change applies from now: an open order takes what the card says when it is completed
- **Without the Product mark they are deleted**, in the same write that takes the mark off, and giving the mark back does not bring
  them back. The consumables themselves and their stock stay. Decided 2026-12-30

## They leave stock with the order

When an order is [completed](../selling/order.md#completing-an-order), by its type at that moment. The type of a guest's order may
change while it is in progress, and the consumables follow. They never stop an order and are not reserved; the balance may go
below zero. A [refund](../selling/refunds.md) returns none. [Cancelling](../selling/order.md#cancelling-a-completed-order-to-stock) a
completed order to stock brings them back with the ingredients, at the figures it moved them: it corrects a typing mistake, and
nothing was packed. Decided 2026-12-30.

## They are not in the price of anything

The material cost, the production price and the markups do not see them, so a product costs the same whatever the type of the
order. **The money is not lost**: in the [month report](../economics/costs.md#ingredients-in-the-month-report) consumables are a
line of their own for each point — what orders took and what counts found missing — and that line is in every total, the profit of
a workshop included. Count differences of a consumable stand there and not in Ingredients.

## `product_consumables`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `product_id` | `UUID NOT NULL REFERENCES products(id)` | A product |
| `order_type` | `VARCHAR(10) NOT NULL` | `on_site`, `takeaway`, `delivery`, `to_stock` |
| `consumable_id` | `UUID NOT NULL REFERENCES products(id)` | A consumable |
| `quantity` | `NUMERIC(14,4) NOT NULL` | In the consumable's base unit, above zero |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

`UNIQUE (product_id, order_type, consumable_id)`.
