---
title: The Product
type: page
tags: [crew_system, operations, catalog, product, flags, categories]
sources: []
related: [product-fields.md, _index.md, recipes.md, units.md, pricing.md, ../organisation/tenancy.md, ../points/capabilities.md, ../_todo.md, ../selling/order.md, product-categories.md, products.md, ../transfers/shipment-and-receipt.md, ../stock/balances.md, ../stock/_index.md, ../../web/catalogue.md, ../stock/conversion.md, consumables.md]
updated: 2027-01-02
stable: false
---

# The Product

**One card for everything a business handles.** Flour, milk, a paper cup, a croissant, a bag of
beans and a cappuccino are all cards of one catalogue. What separates them is not their kind but
what they are allowed to do. Confirmed 2026-12-26.

The catalogue is defined once **per organisation** — a cappuccino in two shops of one network is one
card, not two similar ones, or the network's reports never add up. See
[tenancy](../organisation/tenancy.md).

## Three marks

| Mark | Grants |
|---|---|
| **Ingredient** (`is_stored`) | A balance at a point. Can go into a recipe, can be shipped, is counted |
| **Product** (`is_sold`) | An external price at a point. Is shown for sale and can go into a guest's order or delivery |
| **Consumable** (`is_consumable`) | A balance at a point, as an ingredient has. Goes into no recipe and is not sold: orders take it by their type — see [consumables](consumables.md) |

Ingredient and Product may stand together. **A consumable is neither of them**: Consumable excludes both. A card with no
mark is refused when saved. One form creates all of them. "Ingredient", "Product" and "Consumable" are the words of the
screens. Consumable added 2026-12-30.

## What the marks decide

| Ingredient | Product | Recipe | Behaviour | Example |
|---|---|---|---|---|
| yes | no | no | Bought, goes into recipes | Flour, milk |
| yes | no | no | Filled by [conversions](../stock/conversion.md), goes into recipes | Coffee for drinks |
| yes | no | yes | Prepared to stock, goes into recipes | Dough, a syrup of one's own |
| yes | yes | no | Bought and sold; a sale takes the item itself | A can of cola |
| yes | yes | yes | Prepared to stock, then sold or shipped; a sale takes the item itself | A workshop's croissant |
| no | yes | yes | Has no balance; a sale runs its recipe at that moment | A cappuccino, a slice of cake |
| no | yes | no | Has no balance; a sale takes no ingredients | A tea whose recipe is not written yet |

**A product without a recipe is sold like any other.** It brings its income, and the month report shows how much was sold so,
since its cost is not known. A till cannot refuse a guest over a card nobody filled in. Decided 2026-12-30; it replaces a
product that needs a recipe before it is sold.

**A slice of cake needs no document of cutting.** The cake is in stock; the slice is a product whose
recipe takes a part of a cake — see [recipes](recipes.md#a-recipe-is-written-for-a-quantity). Decided
2026-12-26.

## Why one card and not two

Splitting products from ingredients was proposed and abandoned. The same physical thing is what a
kitchen sells and what a coffee shop consumes: a croissant is the kitchen's product and the shop's
input, and roasted beans are the roastery's product, the shop's input, and also the shop's product
sold by the bag.

As two cards that thing exists twice, has two balances, and needs a conversion at every shipment.
As one, nothing converts: it moves from one point's stock to another's and keeps being itself.

## Categories

**Flat, and a filter rather than a structure.** Milk, coffee, cups. A card belongs to one. One list
serves the stock and what is sold — see [product_categories](product-categories.md). A category may give its products
[fields of their own](product-fields.md). Added 2026-12-31.

## Deleting a card

**A card that is needed no more is deleted, whether it was ever used or not.** It is then nowhere: not in the catalogue, not among the hidden, not
offered anywhere, and its name is free for a new card. It cannot be brought back. Decided 2027-01-02, was: a used card could only be hidden.

- **Refused while the thing is in use now**, and the refusal names each place:
  - a balance at a point, above zero or below
  - a recipe of another card, or what [goes with](consumables.md#what-goes-with-a-product-is-said-on-its-card) a product
  - an open order, a restocking or a count that is not finished, a shipment that has not ended
  - a request that waits for an answer: a new one, and an accepted one whose order was [cancelled](../transfers/requests.md#statuses), until it gets a new order or is declined
  - a completed order whose shipment was [cancelled or not accepted](../transfers/shipment-and-receipt.md#statuses), until it is shipped again and received, or refunded whole: the goods still exist
- **Old orders do not stop it.** A guest's order holds the name, the category and the price of its own
- **The history does not change**: orders, movements, past prices, closed months. Movements and orders between points take the name from the card, so the
  row of a used card stays in the table, marked as deleted and seen only through the history. The row of a card used nowhere is removed
- **Its category is not held by it**: a category whose cards are all deleted is empty and [can be deleted](product-categories.md)
- **What was the card's own goes with it**: its recipe, its limits, its values of fields, what goes with it. Its prices in force end that day
- **Its stock is not moved again.** A refund of an old order gives the money back and returns nothing to stock; a supply, a conversion or an order to stock that holds it is not cancelled
- It needs `catalog.edit`, as hiding does, and is recorded in the audit log

Croissant with almonds stands only in orders of last year: it is deleted at once. Milk is in the recipe of a cappuccino: it is refused, and the cappuccino is named.

## Changing a card

- **Hidden for a while, or [deleted](#deleting-a-card) for good.** A hidden card is not offered and can be shown again
- **The unit is fixed once the card was used**: a balance in grams cannot be read as pieces
- **The Ingredient mark stays while any point holds a balance** of it or a shipment carries it, and so does Consumable
- **An ingredient may be switched to a consumable, and back**, whatever its balance, on a card that is not a product and stands in no
  recipe: the stock, its batches and its history stay. While it is in recipes the switch is refused and they are named. A
  consumable that goes with products is taken off them first, in the same way. Decided 2026-12-30
- **A mark taken off ends the prices that need it, from today.** Without the Product mark the external price ends at
  every point; without the Ingredient mark the internal one does. It is a new row with no
  price, so the history stays, and giving the mark back does not bring a price back. Before saving, the screen names
  the points and the prices that end; the whole change is one write. Whoever changes the card needs
  `catalog.edit` only. Decided 2026-12-27
- **Without the Product mark what goes with the product is deleted too**, in the same write; the screen still names only the
  prices — see [consumables](consumables.md#what-goes-with-a-product-is-said-on-its-card). Decided 2026-12-30
- **A change of the recipe never changes a price.** With a line less, the material cost and the production price go
  down and the markup goes up; the internal and the external price stay until somebody changes them. **Removing the
  recipe is the same**: no price ends and nothing is asked. There is nothing left to calculate from, so the material
  cost, the production price and the markup over them are absent, and what the thing costs a point is its last price
  there, when it has one. Nothing can be made by an order any more, so no ingredients are written off; what lies in stock
  is sold and shipped as before. Decided 2026-12-27
