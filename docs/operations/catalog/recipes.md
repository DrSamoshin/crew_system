---
title: Recipes
type: page
tags: [crew_system, operations, catalog, recipes, production, packaging]
sources: []
related: [_index.md, product.md, units.md, ../points/capabilities.md, ../_todo.md, recipe-lines.md, ../stock/productions.md, ../stock/movements.md]
updated: 2026-09-19
stable: false
---

# Recipes

**One mechanism turns products into products.** Inputs are products; the output is a product. Baking,
roasting, grinding, portioning and packing are the same operation with different contents, so none
of them gets a mechanism of its own.

## When a recipe runs

The output's flags decide, and nothing else does — see [products](product.md#what-the-flags-decide).

| The output is | The recipe runs |
|---|---|
| Stored | **As a production document.** The kitchen bakes two hundred croissants in the morning; inputs leave stock, the output enters it |
| Not stored | **At the moment of sale.** Selling a cappuccino consumes beans and milk; nothing is produced in advance |

## Packing is production

A roastery packing 100 kg of beans into four hundred bags is a production document: input 100 kg of
*beans*, output 400 of *beans, 250 g bag*, at 0.25 kg each. No packaging mechanism exists, because
the recipe already is one.

Opening a bag for the machine is the same document in reverse: one bag in, 0.25 kg of loose beans
out. It is one extra action where a business used to have none, and it is the honest one — the bag
really was opened.

## Unit conversion lives here

A recipe is where a product measured one way meets a product measured another: 0.018 kg of beans in
a cappuccino, 0.25 kg of beans in a bag. Entry is in whatever unit is convenient and the stored
quantity is in the product's base unit — see [units](units.md).

## Not decided

A recipe has **one output**. Processes with several — a roast that yields beans and loss, a cake cut
into pieces of different sizes — are not modelled and have not been needed. Recorded in
[_todo.md](../_todo.md).
