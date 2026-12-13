---
title: Units
type: page
tags: [crew_system, operations, catalog, units, precision]
sources: []
related: [_index.md, product.md, recipes.md, pricing.md, ../_todo.md, recipe-lines.md, products.md, ../stock/balances.md]
updated: 2026-09-19
stable: false
---

# Units

## A base unit per product

Every product has one base unit, and **it is chosen by how the thing actually exists**. Loose beans
are kilograms, milk is litres, cups and croissants are pieces.

Stock always holds the base unit. A recipe or a shipment is entered in whatever unit is convenient
and converted on the way in.

## Packaging makes a separate product

A 250 g bag of beans is **pieces**, and how many grams are inside it is not the catalogue's concern.
Loose beans and a bag of beans are two products, and what connects them is a recipe — see
[recipes](recipes.md#packing-is-production).

This is what removes the need for a selling unit, a typical portion or a per-product conversion
factor: a member of staff sells one bag, not two hundred and fifty grams.

## Families are a validation, not a conversion

Units belong to families — weight, volume, count. The family exists so that a recipe measuring milk
in grams against a balance held in litres is refused when saved. Conversion inside a family is fixed
and known; nothing is entered by hand.

## Quantity carries more decimals than money

A price per kilogram is an ordinary two-decimal number. A quantity is not: a cappuccino takes 0.018
kg of beans and a dough recipe may take 0.0005 kg of yeast. Quantities in stock and in recipes are
therefore stored with noticeably more precision than money, decided once rather than discovered at
the first recipe that rounds to zero.
