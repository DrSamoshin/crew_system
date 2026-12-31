---
title: Catalog
type: topic-index
tags: [crew_system, operations, catalog]
sources: []
related: [../_index.md, product.md, recipes.md, units.md, pricing.md, products.md, product-categories.md, product-fields.md, recipe-lines.md, product-point-prices.md, ../economics/variance.md, ../schema.md, ../access/rights-and-roles.md, ../_todo.md, ../../first-feature.md, consumables.md]
updated: 2026-12-30
stable: false
---

# Catalog

What a business handles: one card for everything, and the recipe that turns some of it into the
rest.

## Logic

- [product.md](product.md) — the card, its marks, and what they decide
- [consumables.md](consumables.md) — cups, lids and napkins, taken by the type of the order
- [product-fields.md](product-fields.md) — fields a category gives its products, as the country of a coffee
- [recipes.md](recipes.md) — one mechanism for baking, roasting, portioning and packing
- [units.md](units.md) — three units, why packaging makes a separate card
- [pricing.md](pricing.md) — material cost, internal price and external price

## Tables

- [products](products.md) — everything a business handles, with its marks and a unit
- [product_categories](product-categories.md) — a flat list, and a filter
- [recipe_lines](recipe-lines.md) — what a product is made of
- [product_consumables](consumables.md#product_consumables) — what goes with a product, by the type of the order
- [product_point_prices](product-point-prices.md) — its external and internal price at a point

## Rights

`org.catalog` — see [rights-and-roles](../access/rights-and-roles.md#stock-and-the-catalogue). Whoever
works with a point's stock reads the names and units they need without it. Prices are the right
`point.prices`.
