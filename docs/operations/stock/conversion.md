---
title: Conversion
type: page
tags: [crew_system, operations, stock, conversion, packs, coffee]
sources: []
related: [_index.md, movements.md, stock-movements.md, balances.md, inventory.md, ../catalog/product.md, ../catalog/products.md, ../catalog/units.md, ../catalog/recipes.md, ../catalog/pricing.md, ../supply/supply.md, ../economics/costs.md, ../access/rights-and-roles.md, ../_todo.md, ../../web/stock.md, ../../web/catalogue.md, ../supply/restocking.md]
updated: 2027-01-02
stable: false
---

# Conversion

One ingredient at a point becomes another: a pack is opened, beans go into the grinder. One balance goes down, the
other goes up, and the cost moves with the goods. Decided 2026-12-29. On the screens in Russian it is "Перевод".

It is not a [shipment](../transfers/shipment-and-receipt.md), which moves goods between points, and not a
[recipe](../catalog/recipes.md), whose composition is fixed: what goes into the grinder is another sort every week.

## What it is for

A coffee shop holds many sorts of beans. Some are sold as whole packs, some by weight, some go into drinks:

| Card | Unit | Marks | Price | Converted into |
|---|---|---|---|---|
| A pack of 1 kg, a pack of 250 g | pieces | ingredient, product | of a pack | the same beans by weight, or coffee for drinks |
| The same beans by weight | grams | ingredient, product | per kilogram | coffee for drinks |
| Coffee for drinks | grams | ingredient | not sold | nothing: recipes take it |

- **A pack and beans by weight are two cards**, since each has its own price: 900 g by weight need not cost nine tenths
  of a pack
- **A card by weight exists only for the sorts sold so**
- **Coffee for drinks is a collecting ingredient**: an ordinary card with the Ingredient mark only, one for each grinder —
  main espresso, sour espresso, filter. Recipes name it and never a sort, so changing the sort in the grinder changes no recipe

Nothing here is about coffee only: any ingredient is converted into any other.

## How it works

- **One into one**: a point, what is taken and how much, what it becomes and how much, a **date — today by default**. Both
  cards are ingredients of the organisation, shown in the catalogue, and differ from each other
- **How much comes out is filled in by the system** and can be corrected: for a pack from
  [what is inside it](../catalog/units.md#what-is-inside-a-pack), when that is said in the unit of what it becomes; else, for two cards with one unit, the same quantity. Otherwise it is
  typed. So 2 boxes of 20 tea bags become 40 bags, and a box bought at 10.00 gives bags at 0.50. Decided 2027-01-02, was: always the same quantity for two cards in pieces
- **The cost moves whole.** What is taken is priced by the [batches walked](balances.md#deduction-walks-batches-oldest-first), and what
  comes in takes that sum: a pack bought at 80 becomes 1000 g at 80. Coffee for drinks therefore costs what the beans
  poured into it did. An internal price is not carried over
- **It is an arrival like any other**: it sets the [last price](balances.md#the-last-price) of what came in, and into a
  negative batch it sets that batch's price, as a supply does
- **It is neither used nor sold**: the [month report](../economics/costs.md#ingredients-in-the-month-report) does not count it.
  The coffee is used when a drink is sold or a count finds it missing

## No more than is available

Unlike a sale, a conversion is refused above what is [available](balances.md#on-hand-reserved-available), and the refusal names the
figure. Nobody is waiting at the counter for it, and a pack that is on the shelf but not in the system means a supply was not entered
or a [count](inventory.md) is due.

## The day

Today or earlier, not later, and not before the last count of either product — see
[movements](movements.md#the-day-of-a-movement).

## A mistake

A conversion is not edited. It is **cancelled**: both movements are written back on its own day, at the figures they had. It is refused,
with the reason named, when either product was counted since, or when what came in is not all available any more. Then it is
converted back, or corrected by a count. It is cancelled once and stays in the history, with who did it and when.

## Rights

`stock.edit` at the point, for converting and for cancelling: a barista pours beans into the grinder and need not be able to
change recipes. No right of its own. Costs are seen with `prices.view`. Cards, recipes and what is inside a pack are `catalog.edit` — see
[rights-and-roles](../access/rights-and-roles.md#stock-and-the-catalogue).

## Not in it

**A prompt to open a pack** when beans by weight run out while they are sold. It belongs to the moment of the sale and comes with guests'
orders — see [_todo.md](../_todo.md).
