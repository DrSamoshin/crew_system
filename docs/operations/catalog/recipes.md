---
title: Recipes
type: page
tags: [crew_system, operations, catalog, recipes, production, packaging]
sources: []
related: [_index.md, product.md, units.md, ../points/capabilities.md, ../_todo.md, recipe-lines.md, ../stock/movements.md, ../selling/order.md, ../stock/inventory.md, ../../web/catalogue.md, ../stock/conversion.md, consumables.md]
updated: 2026-12-30
stable: false
---

# Recipes

**One mechanism turns ingredients into products.** Inputs are cards kept in stock; the output is a
card. Baking, roasting, grinding, portioning and packing are the same operation with different
contents, so none of them gets a mechanism of its own.

## When a recipe runs

The output's marks decide, and nothing else does — see [product](product.md#what-the-marks-decide).

| The output is | The recipe runs |
|---|---|
| An ingredient, kept in stock | **When an order to stock is completed.** The kitchen bakes croissants in the morning; ingredients leave stock, croissants enter it — see [order](../selling/order.md#an-order-to-stock) |
| Only a product | **When a guest's order is completed.** Selling a cappuccino takes beans and milk; nothing is prepared in advance |

**As much is written off as was made.** Planned 60 and made 57 writes ingredients off for 57. What was
spoilt on the way is not entered: it shows as a difference at the next
[count](../stock/inventory.md). Decided 2026-12-27.

## One recipe for the whole organisation

A card has one recipe, the same at every point. **Where the recipe differs, it is another product** with a
card of its own: a cappuccino on other beans or with another amount of milk is not the same cappuccino. **So is a size**: cappuccino 250 ml and 350 ml are two
cards, each with its recipe and its prices.
Decided 2026-12-27.

## A recipe is written for a quantity

A dough recipe makes 40 croissants, and that is how a baker knows it: the recipe says **for how much**
it is, and lists what goes into that much. A slice of cake is a recipe for 8 pieces that takes one
cake. For a cappuccino the quantity is 1.

What one unit takes is a division done by the system, so a third of a cake is exact rather than
`0.3333`. Decided 2026-12-27.

The recipe also says how many minutes that quantity takes from start to end, for the
[production price](pricing.md#the-production-price-goes-by-the-time-of-making).

## Packaging of a sale is not in the recipe

A cup, a lid and a napkin depend on how the order is handed over, so they are [consumables](consumables.md) of the product and
not lines of its recipe: the recipe and the cost of a cappuccino are the same on site and to go. Decided 2026-12-30; it
replaces packaging as an ingredient (2026-12-26). **What is part of the product itself stays a line**: the bag that beans are
sold in.

A roastery packing beans into bags is a recipe too: a *250 g bag of beans* takes 250 g of beans and one
empty bag. Opening a bag is not a recipe but a [conversion](../stock/conversion.md): the sort differs every time. Changed
2026-12-29, was: the reverse recipe.

## Semi-finished goods

Dough and a syrup of one's own are ingredients with a recipe. They are prepared to stock like a
croissant and then go into other recipes. **A recipe takes them from stock and never runs theirs**: an
order for croissants does not make the dough by itself. Decided 2026-12-27.

A recipe that contains its own output, directly or through others, is refused.

## A recipe may name a collecting ingredient

A cappuccino takes 18 g of *coffee for drinks*, not of a sort. Beans of any sort are [converted](../stock/conversion.md) into it as
they go into the grinder, so the recipe stays as it is and its cost follows what was poured in. Decided 2026-12-29.

## A change applies from now

A recipe holds no history. What an order took is in its movements, so a change never reaches what was
already made; an open order takes the recipe as it stands when it is completed.

## Not decided

A recipe has **one output**. A process with several — a roast that yields beans and loss — is not
modelled and has not been needed. Recorded in [_todo.md](../_todo.md).
