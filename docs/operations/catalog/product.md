---
title: The Product
type: page
tags: [crew_system, operations, catalog, product, flags, categories]
sources: []
related: [_index.md, recipes.md, units.md, pricing.md, ../organisation/tenancy.md, ../points/capabilities.md, ../_todo.md, ../selling/order.md, product-categories.md, products.md, ../transfers/shipment-and-receipt.md, ../stock/balances.md, ../stock/_index.md]
updated: 2026-09-19
stable: false
---

# The Product

**One entity for everything a business handles.** Flour, milk, a paper cup, a croissant, a bag of
beans and a cappuccino are all products. What separates them is not their kind but what they are
allowed to do.

The catalogue is defined once **per organisation** — a cappuccino in two shops of one network is one
product, not two similar ones, or the network's reports never add up. See
[tenancy](../organisation/tenancy.md).

## Two flags

| Flag | Grants |
|---|---|
| **Stored** | A balance at a point. Can be an input to a recipe, can be shipped, appears in stock |
| **Sold** | A price at a point. Appears on the tablet and can go into an order |

A product with neither flag is meaningless and is refused when saved.

## What the flags decide

The pair is not only a filter for the interface. It determines what happens when the product is
sold:

| Stored | Sold | Behaviour | Example |
|---|---|---|---|
| yes | no | An input to recipes only; never appears in selling | Flour, yeast |
| yes | yes | Has a balance; a sale deducts the product itself | Croissant, a 250 g bag of beans, a bottle of cola |
| no | yes | Has no balance; a sale runs its recipe at that moment | Cappuccino |
| no | no | Refused | — |

The third row is the difference between explicit and implicit production, and it falls out of the
flags rather than needing a rule of its own: a kitchen bakes croissants as a document in the morning
because they are stored; nobody produces a cappuccino as a document, because it is not.

## Why one entity and not two

Splitting products from ingredients was proposed and abandoned. The same physical thing is what a
kitchen sells and what a coffee shop consumes: a croissant is the kitchen's product and the shop's
input, and roasted beans are the roastery's product, the shop's input, and also the shop's product
sold by the bag.

Under two entities that thing exists twice, has two balances, and needs a conversion at every
shipment — with a flag saying which product becomes which ingredient, and an automatic
one-to-one recipe to carry it. All of that machinery existed to repair the split. Merged, nothing
converts: a product moves from one point's stock to another's and keeps being itself.

## Categories

**Flat, and a filter rather than a structure.** Milk, coffee, cups. A product belongs to one.

One list serves both the stock screens and the tablet's menu. Categories holding nothing sellable
simply do not appear on the tablet, because the *sold* flag already filters it, so the two uses do
not need two lists.
