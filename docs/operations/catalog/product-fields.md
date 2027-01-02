---
title: Fields of a Product by Category
type: page
tags: [crew_system, operations, catalog, categories, fields, online-shop]
sources: []
related: [_index.md, ../access/rights-and-roles.md, ../../web/design.md, ../schema.md, ../../first-feature.md, units.md, product.md, products.md, product-categories.md, ../_todo.md, ../../web/catalogue.md]
updated: 2027-01-02
stable: false
---

# Fields of a Product by Category

**Discussed with the owner and [drawn](../../web/catalogue.md#a-category) 2026-12-31, [in the scope](../../first-feature.md#in-scope).** Coffee needs its roaster, country, processing and roast. Today they stand in the
name, where they cannot be filtered by. A category says which fields its products have, and a product holds their values.

- **A field belongs to the organisation and is switched on for the categories that need it.** Country is one field for beans and for drip bags, so one filter works over
  both, in the catalogue, in stock and later in an online shop. Milk and cups have no fields
- **Every field is optional.** An empty one is not stored and not shown on the card
- **Three kinds**: one value, several values — a blend of Brazil and Ethiopia — and a number. The kind and the unit do not change: a wrong field is deleted and entered anew
- **A number** is from 0, with up to four decimals, as quantities have; its unit may be left empty. The thousands are parted from 10,000 up, so a year reads 2025 and a
  height 1900 m
- **A value is chosen from those already entered, or [a new one is added](../../web/design.md#choosing-from-a-list) while a card is filled in**, stored when the card is saved. It is stored once and products point to it: a mistake corrected in it is corrected in every product
- **Different packs are different products**: 250 g and 1 kg of one coffee are two cards with fields of their own. There is nothing above them. Decided 2026-12-31
- **A value renamed to one that exists becomes it**: the products of both have the one value, and the screen says beforehand how many change. So a word entered
  twice is put right.
- **A value is deleted whether products have it or not**: it is taken off all of them in the same write, hidden cards too, and the screen says beforehand from how many. Where it was the only
  value, the field of that product is left empty; of several values the others stay. Nothing else of the product changes. It cannot be brought back but by hand, product by
  product. Recorded in the audit log with the products it was taken off. Decided 2027-01-02, was: only a value no product has
- **A field is deleted while no product has a value of it**, with its unused values and from every category that has it, which the confirmation names; with values it is only
  taken off a category. Taken off all of them it stays among those offered, and is deleted there when it has no values
- **A field taken off a category keeps the values** of its products, unseen; switched on again, they are back. A product moved to another category keeps
  the values of the fields that category has too, and the others are kept unseen in the same way
- **The order of the fields in a category** is their order on a product and among the filters
- **The weight of a pack is no field**: a card has it already as [what is inside one piece](units.md#what-is-inside-a-pack)
- **Rights**: `catalog.view` and `catalog.edit`, as for the card itself. Whoever works with a point's stock reads the fields and their values without them, as the
  [names and categories](../access/rights-and-roles.md#stock-and-the-catalogue). Points have no fields of their own

## Finding by a field

The same in the catalogue and in the balances of a point; an online shop takes the same rules later. Decided 2026-12-31.

- **The search looks into the values too**: "ethiopia" finds every coffee from there, whatever its name
- **Under a name stand the first three fields that are filled in**, in the order of the category; the category itself when none is
- **Several categories may be chosen at once**
- **One button, Filters**, stands beside the categories while a chosen category has fields, and is absent otherwise. It opens the fields of the chosen categories, each once,
  in the order of the first category that has it
- **Values of one field add up, fields narrow each other**: Ethiopia or Kenya, and Washed. A number is asked from and to
- **Each value says how many products it would show** with the rest that is chosen; one that would show none is grey and is not
  pressed, and a value that no product of the chosen categories has is not there at all. In the balances the products of that point are counted
- **The values of a field stand by how many products of the chosen categories have it**, the most first, then by name. That number is counted without the filters, so
  the order does not move while values are chosen; the number shown beside a value does change. The common ones are then the first five. Decided 2027-01-01, was: by name
- A category taken off the choice takes off the filters by the fields that only it had

## Another pack of the same coffee

**Create a similar card**, on a card, opens the form of a new one filled in from it: category, unit, marks, what is inside one piece, the VAT of its sales and every field. The
name is there to be changed. **Prices, stock, the recipe and what goes with it are not copied**: the new pack has its own. Afterwards the two cards are not tied, and a
correction in one does not touch the other. It is for any card, with fields or without. Decided 2026-12-31.

## Tables

All are the organisation's, as [products](products.md) and [product_categories](product-categories.md) are.

| Table | Holds | Columns |
|---|---|---|
| `product_fields` | The fields of the organisation | `org_id`, `name` unique in any letter case, `kind` `one`, `many` or `number`, `unit` for a number |
| `category_fields` | Which fields a category has, and their order | `category_id`, `field_id`, `position`; unique on the pair |
| `product_field_options` | The values to choose from | `field_id`, `name` unique in the field in any letter case |
| `product_field_values` | The values of a product | `product_id`, `field_id`, and either `option_id` or `number`; several rows for a field of several values |

**Not one JSON column on the product**: a misspelt country would be a country of its own, and a rename would go through every product.

## Later

- What an online shop needs of a category besides: a picture, a description, the order
