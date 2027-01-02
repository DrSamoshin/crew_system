---
title: Catalogue
type: page
tags: [crew_system, web, ui, catalogue, recipes, prices]
sources: []
related: [../operations/catalog/product-fields.md, _index.md, stock.md, costs.md, design.md, languages.md, ../operations/catalog/product.md, ../operations/catalog/recipes.md, ../operations/catalog/pricing.md, ../operations/catalog/units.md, ../operations/access/rights-and-roles.md, design/screens/catalogue/_index.md, ../first-feature.md, ../operations/stock/conversion.md, sales.md, ../operations/catalog/consumables.md, schedule.md]
updated: 2027-01-02
stable: false
---

# Catalogue

A section of its own: the cards of everything the business handles. What a card is and what its marks
decide is in [product](../operations/catalog/product.md). Drawn and gone through with the owner 2026-12-27.

Shown with `catalog.view`, changed with `catalog.edit`. Costs and prices need `prices.view` and
`prices.edit` at the point — see
[rights-and-roles](../operations/access/rights-and-roles.md#stock-and-the-catalogue).

Two tabs under the title, as [Employees](staff.md) has them: **Cards** and **Categories**, both with `catalog.view`. The first is not called Products:
ingredients and consumables are there too, and Products is a filter in it. Decided 2027-01-01, was: one list, and the categories in a window.

## The list

`/orgs/{org_id}/catalogue`, the tab Cards

- **A row**: name with its category, the marks, the unit, at how many points it is sold. It opens the card.
  What its recipe is for is said on the card and not here, on a phone either. Decided 2026-12-30
- **The list scrolls inside its block** on a desktop: the title, the search with the filters and the head of the table stay in view, as the days do
  in the [schedule](schedule.md). On a phone the search and the filters stay at the top and the cards scroll under them. Decided 2026-12-31
- **Search by name, a category, All / Ingredients / Products / Consumables**. Hidden cards are seen with [Show only hidden](design.md#patterns), alone and
  without the others. All of it is kept when a card is opened and one [comes back](design.md#patterns)
- **VAT of its sales**, on a card with the mark Product, in Add a card and Edit, as soon as the organisation has set it; the organisation's rate while it is not changed — see
  [where a rate is entered](../operations/economics/point-economics.md#vat)
- **Add a card**: one form for all of them — name, category, unit — grams, millilitres or pieces — and the marks. **Consumable
  excludes the other two**: choosing it takes them off, and choosing one of them takes it off. Decided 2026-12-30. The recipe and the prices are added on the card. With Pieces
  chosen and the mark Ingredient it also asks [what is inside one](../operations/catalog/units.md#what-is-inside-a-pack), in grams, millilitres or pieces, which may be left
  empty; it is changed there later, also when the unit is locked, and stands among the card's details, for an ingredient in pieces only:
  after Unit on a desktop, after In stock on a phone, with a dash when it was not said. A drink made for the guest has nothing to open, so
  neither its form nor its card has the field. Decided 2026-12-31

## A card

`/orgs/{org_id}/catalogue/{product_id}`

- **Consumables**, on a card with the mark Product: a table of [what goes with it](../operations/catalog/consumables.md#what-goes-with-a-product-is-said-on-its-card),
  a row for each consumable and a column for each type of order. Edit opens it as a dialog: a consumable is chosen from the
  catalogue and its quantity typed under each type, empty for none. A consumable's own card has no recipe and no prices, and says with
  which products it goes
- **Details**, as many columns on a desktop as there are fields, over the whole width: category, unit, how much is in stock and at how many points, how many recipes it goes into, and the **time to make**: the
  [minutes of its recipe](../operations/catalog/recipes.md), "2 min", with the quantity when it is not one, "60 min for 40 pcs"; a dash without them. It is
  changed in the recipe. What happens when it is sold is not said there: the marks and the recipe say it. Decided 2026-12-31
- **A card with the mark Product alone, as a drink made for the guest, shows neither how much is in stock nor what it goes into**: it
  [has no balance](../operations/catalog/product.md#what-the-marks-decide). Both are shown all the same while it has something in stock or stands in a recipe. A consumable
  shows its stock always. Decided 2026-12-31
- **Goes into** is pressed when there is something: "2 recipes" opens a list of the products whose recipe takes this card, by name, each
  with its category, and a press on one opens its card. It is a list under the field on a desktop and a bottom sheet on a phone. A hidden card
  stands there with the badge Hidden. "No recipe" is plain text. A consumable's card opens the products it goes with in the same
  way. Decided 2026-12-31
- **Recipe**: for how much it is and the minutes, then each ingredient with one quantity — for as much as the recipe is for: "For 1 pc",
  "For 40 pcs". **No prices, no costs and no choice of a point**: a recipe is one for every point, and what the thing costs each of them
  stands in Prices. Decided 2026-12-31, was: the price of each ingredient at a chosen point. No recipe — an empty state with Add a recipe
- **Prices**, a row for each point: what the thing
  [costs the point](../operations/catalog/pricing.md#what-an-ingredient-costs-in-a-calculation) and the production
  price, calculated, then the internal and the external price, each with its markup in percent over the production
  price, or over the cost while there is none. There is no separate column for the material cost: where the point makes
  the thing, what it costs is that. Change opens the prices of that point; a change is a new row from today, and the
  earlier prices are listed there with the date they started, without who set them — that is in the audit log. Decided
  2026-12-27. An empty price means that the product is not sold, or ships at cost
  **The internal price is there only on a card with the mark Ingredient and a recipe**: a thing made and kept in stock, which other
  points can take. A drink made for the guest has the external price alone: neither the
  column Internal price nor its markup is shown on such a card. **A price that outlived its recipe** is shown, with its column, while it is in
  force, and Change offers only to end it; a new one needs the recipe again. Decided 2026-12-31
- **Limits**, on a card kept in stock — with the mark Ingredient or Consumable: a row for each point where the reader holds
  `stock.view`, with what is available there, in red when it is below the minimum, and the [minimum and up to](../operations/supply/restocking.md#limits);
  without them a dash, on a phone "Not set". Change, with `purchasing.edit` at that point, opens a dialog; on a phone a press on the row opens it as a page.
  It says what is available and what is coming, and asks the two fields; emptying both removes the limits. The same figures as in the tab [Limits](stock.md#limits) of a point. A closed point is not listed; with no such point the block is absent. Decided
  2026-12-31
- **Edit** opens the form of a new card, titled "Change the card": name, category, unit and the marks. The unit is
  shown and locked once the card was used. Decided 2026-12-27
- **Taking off a mark while a price needs it** asks first: which prices end today and at which points — see
  [changing a card](../operations/catalog/product.md#changing-a-card). Without `prices.view` at a point its price is
  named without the figure
- **Hide and Delete**, two buttons, on every card. Hide acts at once; a hidden card has Show again in its place
- **Delete is confirmed**: "Croissant is deleted for good. Old orders and the history stay as they are." **While it is [in use](../operations/catalog/product.md#deleting-a-card)**
  the dialog says so instead, has no Delete, and lists where: the stock of Gedimino 12, the recipe of Cappuccino, order 17. What the reader may open is a link. The
  server says it before the question is asked, so nobody learns it from a refusal. After Delete the catalogue opens. Decided 2027-01-02, was: Delete in place of Hide on a card that looked unused

## The recipe

A dialog, on a phone a page: the quantity it is for, the minutes it takes from start to end, then ingredients with a
quantity and a unit of entry. **It shows no prices and no cost**: a recipe holds none, and what one piece costs is on the
card as soon as the recipe is saved. Decided 2026-12-27. **Saving it with no ingredients removes the recipe**, and a line
in the dialog says so; no price changes. It applies from now — see
[recipes](../operations/catalog/recipes.md#a-change-applies-from-now).

## Filters by fields

One look here and in [Balances](stock.md#balances); the rules are in [product-fields](../operations/catalog/product-fields.md#finding-by-a-field).

- **Categories** is a list with check marks: "Coffee beans, Drip bags", "3 categories" when they do not fit
- **Filters**, with how many are chosen, opens a drawer on a desktop and a full page on a phone: a block for each field, the first five values, [the most common first](../operations/catalog/product-fields.md#finding-by-a-field), and Show all under them; at
  the bottom Clear and "Show 4 products", the number changes as values are chosen
- **The first three fields that are filled in stand under the name** in both lists; the category when none is
- **What is chosen stands over the list**, each with a cross, and Clear all at the end. On a phone the line scrolls sideways
- Kept, as every filter, when a card is opened and one [comes back](design.md#patterns)

## The categories

`/orgs/{org_id}/catalogue/categories`, the tab Categories. It looks and works as the tab Cards does.

- **A row**: the name, the fields of the category in their order, a dash when it has none, and how many cards it has. The whole row opens
  [its card](#a-category). By name, as the cards are. On a phone the first three fields and how many more, or No fields
- **Nothing is changed in the list**: Rename, Hide, Show again and Delete are on the card only
- **Search by name** and [Show only hidden](design.md#patterns), kept when a card is opened and one comes back
- **Add a category**, with `org.catalog.edit`, where Add a card stands on the other tab: at the top right, on a phone pinned to the bottom. It opens a window with the
  name alone; a refused name is said there. When it is added, the card of the new category opens, where its fields are added
- **While there is no category**, the list says so and offers to add one to whoever may
- The categories of [costs](costs.md#costs) keep their window: they have no card. Decided 2027-01-01

## A category

`/orgs/{org_id}/catalogue/categories/{category_id}`, opened from the tab Categories, and the link over the title leads back there. What the fields are is in
[product-fields](../operations/catalog/product-fields.md).

- **The title** with Rename in Edit, and Hide; Delete in place of Hide while it has no products. While [a count of it is open](../operations/catalog/product-categories.md) the dialog says where and has no Delete
- **Fields**: name, kind, the values entered so far, in how many of the category's products it is filled in, and the other categories that have it. Rows are dragged into
  another order. **Add a field** opens a window: above, the fields of the organisation that this category has not, each with
  its kind, the categories that have it and Add; below, a new one: name, kind, and the unit for a number
- **A field opens** a window: its name with Rename, its kind and its categories, then its values, each with how many products of the organisation have it, Rename and Delete; Add a value
  enters one beforehand. **Delete is confirmed**: "Tasty is taken off 34 products. Their Roaster is left empty"; of a field of several values, "The other values stay". One
  that nobody has is deleted at once. Decided 2027-01-02, was: Delete only for one that nobody has. A number shows the least and the greatest instead of values. **Take off this category** says that the values are kept. While no product has a value there
  is **Delete** beside it, confirmed; so is a field in no category, beside Add in the window Add a field. Every
  change is saved at once, and Done closes the window
- **Products**: the category's cards with their first three filled-in fields under the name; what is inside one piece and how much is in stock; a row opens the card. Hidden ones are not there

On **a card** the category opens its own card, and the fields stand in a block of their own, titled by the category, under the details; only those filled in. Edit has all of them, under
the category. A card with none filled in shows Add beside the title of the block.

## A similar card

**Create a similar one** stands beside Hide and Edit on a desktop and under the prices on a phone, with `catalog.edit`. It opens New card
[filled in from this one](../operations/catalog/product-fields.md#another-pack-of-the-same-coffee), the name selected so that typing replaces it; Add waits until the name differs. A line under
the title says what is not copied. When it is added, the new card opens.

**The form of a card with fields**, new or changed, has them under the marks, titled by the category, two in a row on a desktop. One value and several values are the list with typing, where a new value is added; several
stand in the field as chips. Another category chosen in the form brings its own fields.

## Mock-ups

How they look — read with [design](design.md). Behaviour stays as described above.

- [catalogue a field of a category desktop](design/screens/catalogue/catalogue-a-field-of-a-category-desktop.png)
- [catalogue a field of a category phone](design/screens/catalogue/catalogue-a-field-of-a-category-phone.png)
- [catalogue add a card desktop](design/screens/catalogue/catalogue-add-a-card-desktop.png)
- [catalogue add a card phone](design/screens/catalogue/catalogue-add-a-card-phone.png)
- [catalogue add a card with vat desktop](design/screens/catalogue/catalogue-add-a-card-with-vat-desktop.png)
- [catalogue add a card with vat phone](design/screens/catalogue/catalogue-add-a-card-with-vat-phone.png)
- [catalogue add a category desktop](design/screens/catalogue/catalogue-add-a-category-desktop.png)
- [catalogue add a category phone](design/screens/catalogue/catalogue-add-a-category-phone.png)
- [catalogue add a consumable desktop](design/screens/catalogue/catalogue-add-a-consumable-desktop.png)
- [catalogue add a consumable phone](design/screens/catalogue/catalogue-add-a-consumable-phone.png)
- [catalogue add a field desktop](design/screens/catalogue/catalogue-add-a-field-desktop.png)
- [catalogue add a field phone](design/screens/catalogue/catalogue-add-a-field-phone.png)
- [catalogue add a similar card desktop](design/screens/catalogue/catalogue-add-a-similar-card-desktop.png)
- [catalogue add a similar card phone](design/screens/catalogue/catalogue-add-a-similar-card-phone.png)
- [catalogue card desktop](design/screens/catalogue/catalogue-card-desktop.png)
- [catalogue card phone](design/screens/catalogue/catalogue-card-phone.png)
- [catalogue card with consumables desktop](design/screens/catalogue/catalogue-card-with-consumables-desktop.png)
- [catalogue card with consumables phone](design/screens/catalogue/catalogue-card-with-consumables-phone.png)
- [catalogue card with fields desktop](design/screens/catalogue/catalogue-card-with-fields-desktop.png)
- [catalogue card with fields phone](design/screens/catalogue/catalogue-card-with-fields-phone.png)
- [catalogue categories desktop](design/screens/catalogue/catalogue-categories-desktop.png)
- [catalogue categories phone](design/screens/catalogue/catalogue-categories-phone.png)
- [catalogue category desktop](design/screens/catalogue/catalogue-category-desktop.png)
- [catalogue category phone](design/screens/catalogue/catalogue-category-phone.png)
- [catalogue change the limits desktop](design/screens/catalogue/catalogue-change-the-limits-desktop.png)
- [catalogue change the limits phone](design/screens/catalogue/catalogue-change-the-limits-phone.png)
- [catalogue change the prices desktop](design/screens/catalogue/catalogue-change-the-prices-desktop.png)
- [catalogue change the prices phone](design/screens/catalogue/catalogue-change-the-prices-phone.png)
- [catalogue choose an ingredient desktop](design/screens/catalogue/catalogue-choose-an-ingredient-desktop.png)
- [catalogue choose an ingredient phone](design/screens/catalogue/catalogue-choose-an-ingredient-phone.png)
- [catalogue edit the consumables desktop](design/screens/catalogue/catalogue-edit-the-consumables-desktop.png)
- [catalogue edit the consumables phone](design/screens/catalogue/catalogue-edit-the-consumables-phone.png)
- [catalogue edit the recipe desktop](design/screens/catalogue/catalogue-edit-the-recipe-desktop.png)
- [catalogue edit the recipe phone](design/screens/catalogue/catalogue-edit-the-recipe-phone.png)
- [catalogue filters desktop](design/screens/catalogue/catalogue-filters-desktop.png)
- [catalogue filters phone](design/screens/catalogue/catalogue-filters-phone.png)
- [catalogue list desktop](design/screens/catalogue/catalogue-list-desktop.png)
- [catalogue list phone](design/screens/catalogue/catalogue-list-phone.png)
- [catalogue what it goes into desktop](design/screens/catalogue/catalogue-what-it-goes-into-desktop.png)
- [catalogue what it goes into phone](design/screens/catalogue/catalogue-what-it-goes-into-phone.png)
