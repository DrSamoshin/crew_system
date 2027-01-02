---
title: Units
type: page
tags: [crew_system, operations, catalog, units, precision]
sources: []
related: [product-fields.md, _index.md, product.md, recipes.md, pricing.md, ../_todo.md, recipe-lines.md, products.md, ../stock/balances.md, ../stock/stock-balances.md, ../../web/catalogue.md, ../stock/conversion.md]
updated: 2027-01-02
stable: false
---

# Units

## Three base units

Every card has one unit: **grams, millilitres or pieces**. Stock, recipes, shipments and counts are all
held in it. Decided 2026-12-27; it replaces a choice among grams, kilograms, millilitres and litres.

**Kilograms and litres are for entering and reading.** A supply of 5 kg is stored as 5000 g; a balance
of 4200 g is shown as 4.2 kg. From 1000 up the larger unit is shown, below it the smaller one.

## Packaging makes a separate card

A 250 g bag of beans is **pieces**. Loose beans and a bag of beans are two cards. A roastery that packs connects them by a
[recipe](recipes.md#packaging-of-a-sale-is-not-in-the-recipe); a coffee shop that opens a bag makes a
[conversion](../stock/conversion.md).

This removes the need for a selling unit, a typical portion or a conversion factor per product: a
member of staff sells one bag, not two hundred and fifty grams.

## What is inside a pack

A card in pieces may say **what is inside one: 1000 g, 330 ml, 20 pieces**. Decided 2026-12-29, pieces 2027-01-02. It only fills in how much comes out of a
[conversion](../stock/conversion.md), where it can be corrected; stock, prices, recipes and sales stay in pieces. It may be left
empty and changed at any time: conversions already made do not move.

**Pieces inside a piece** are of another card: a box of tea holds 20 tea bags. The box and the bag are two cards in pieces, the box says 20 pieces, and recipes take the
bag. Which card is inside is not said: it is chosen when the box is converted.

## Weight is not volume

Grams and millilitres never convert into each other: milk is held in one of them, and its recipes are
written in the same one. A quantity in another unit is refused when saved.

## A price is said per kilogram, litre or piece

Nobody knows the price of a gram. Prices are entered and shown per kg, per litre or per piece, and held
per base unit with enough decimals — see [stock_balances](../stock/stock-balances.md).

A quantity carries four decimals: half a gram of yeast is an ordinary line of a recipe.
