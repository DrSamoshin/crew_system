---
title: Price
type: page
tags: [crew_system, operations, catalog, pricing, channels, snapshot]
sources: []
related: [_index.md, product.md, units.md, ../discounts/directory.md, ../transfers/shipment-and-receipt.md, ../economics/variance.md, ../economics/profit.md, ../access/visibility.md, ../_todo.md, ../selling/order.md, ../selling/_index.md, product-point-prices.md, ../discounts/_index.md, ../transfers/_index.md, ../points/capabilities.md, ../economics/month-close.md, ../economics/_index.md, ../stock/stock-movements.md, ../stock/movements.md, ../../web/catalogue.md, ../stock/conversion.md]
updated: 2026-12-31
stable: false
---

# Price

## Four figures of one thing

Decided 2026-12-27. Two are calculated by the system, two are set by the points, and they are never mixed:

| Figure | Where it comes from | Example |
|---|---|---|
| **Material cost** | Calculated from the recipe: ingredients, packaging included | 0.53 |
| **Production price** | Calculated: the material cost with a share of what the point costs — labour, energy, rent | 1.53 |
| **Internal price** | Set by the point that makes it: what other points take it at | 1.80 |
| **External price** | Set by the point that sells it: what a guest pays | 2.60 |

**Internal and external prices are shown with their markup in percent.** The markup is information: a price
is a ready figure, not a percentage.

**Material cost and production price inform and are never charged.** They follow the recipe, the prices of
ingredients and the costs of the point. Labour, energy and rent are already costs of the point in the
[month report](../economics/costs.md); goods in stock are valued at what their ingredients cost, or the same
money would be counted twice.

## The production price goes by the time of making

A recipe says how many **minutes its quantity takes from the start of making to the end**, the oven
included: 120 minutes for 40 croissants. Decided 2026-12-27.

```
an hour of the point = what the point cost in the last ended month, without ingredients
                       / hours in the shifts worked there that month
production price     = material cost + minutes for one x an hour of the point / 60
```

A workshop that cost 8,400 for 420 hours has an hour of 20. The croissant takes 3 minutes, 1.00, and with
materials of 0.53 its production price is 1.53.

- **What the point cost is the whole of its month**: pay with taxes, its costs, the write-off of its
  equipment and **its share of the shared costs** — the month report
  [after distribution](../economics/costs.md#what-a-month-costs), less ingredients. Decided 2026-12-27
- **It is a figure of a point**: the same recipe costs more where an hour costs more
- **Whoever holds `prices.view` at the point sees it with the minutes and the hour**, without `costs.view` or
  `payroll.view`: the hour is a sum of pay, rent, equipment and shared costs. Decided 2026-12-27
- **Only the recipe's own minutes count.** The time of dough is in the internal price of dough — see
  [what an ingredient costs](#what-an-ingredient-costs-in-a-calculation)
- **Things made side by side each carry their full time**, so together they may show more than the point
  cost. The figure informs and is not summed
- **Without minutes in the recipe, or a month of the point to take the hour from, there is no production
  price**, and Prices on the card says which is missing. A thing without a recipe has none either: a can of cola is what it
  was bought at

## What an ingredient costs in a calculation

Material cost and production price are figures of a point. **Only what the recipe names is counted, each
ingredient at its price in the stock of the point.** The recipe of an ingredient is not opened: a croissant whose
recipe has dough takes dough, and one whose recipe has flour and butter takes those, whether or not the point also
makes dough. Decided 2026-12-27:

- **Bought, [converted](../stock/conversion.md) or accepted from another point**: its [last price](../stock/balances.md#the-last-price) there
- **Made by the point itself** — dough, a syrup: the internal price its last batch carries, since that price already
  holds the work on it; the last price when the batch carries none
- **Its minutes are never added** to those of the product: they are inside the internal price
- **Never had by the point**: its internal price in force there, else its own material cost by its recipe. A bought
  one has no price: the material cost and the production price are absent, and Prices on the card names the ingredients that
  have none

**This is the price of an ingredient wherever a reader sees one**: in an order to stock among what leaves the stock. The card
shows no prices of ingredients, only what the thing costs each point — see [catalogue](../../web/catalogue.md#a-card). What was bought has the price of its supply; what the workshop prepared has the internal price given
to it, since other ingredients, labour, rent and time are in it.

**The month report keeps to what was spent.** A batch holds both figures, and a movement takes the cost of the
bought ingredients: wages and rent are lines of the report already, and would be counted a second time through the
internal price of dough used at the same point. Decided 2026-12-27.

**What a thing costs a point** depends on how it last came there. Decided 2026-12-27:

- **By a shipment, a supply, a conversion or the opening count**: its last price there, 1.10 for a croissant a coffee shop
  accepted
- **The point makes it** — it last came from an order to stock of this point that was not cancelled, or never was there — and it has a
  recipe: the material cost by the recipe today, and not the price of the last batch. Butter that went up
  yesterday is seen at once, and a price is set for what will be baked. Until orders to stock exist, only what never
  was at the point is counted so

A surplus found by a later count changes nothing here. Sums of stock and the profit on shipments stay by batches.

## Prices belong to a point

- **The external price** is set at each point that sells: two coffee shops on different streets may ask
  differently
- **The internal price** is set at the point that makes the thing, and is one for everybody it ships to

There is no organisation-wide price and no default to inherit. A price is a decision about a local
market — see [concept](../overview/concept.md#an-opinionated-product).

## The internal price travels with the goods

- **When goods are made**, the batch takes both figures: its material cost and the
  internal price of that moment. A later change of the price does not touch goods already made
- **While the goods are at the workshop they are valued at material cost.** What is lost there is lost at
  cost
- **When an order for a coffee shop is completed**, the difference between the internal price and the cost is the workshop's
  profit — see [order](../selling/order.md#between-points-nobody-pays). When the coffee shop accepts them, the internal price
  becomes what they cost it
- **From then on they are ordinary stock**: shipped to another coffee shop they go at that same figure,
  with no second markup and no profit

**What was bought ships at what it cost.** Flour sent by a workshop to a coffee shop carries no markup,
and neither does something made at a point with no internal price.

## A change of price starts a new row

A new price is written from the day of the change and the old one stays, so nothing calculated before
moves — see [product_point_prices](product-point-prices.md#a-change-is-a-new-row). An ingredient's price
comes with each supply: a new price makes a new [batch](../stock/balances.md), and what was taken before
keeps the old one. Decided 2026-12-27.

## Set by the base unit of the card

A price is per kilogram, litre or piece — see [units](units.md). A packaged good is a card of its own
measured in pieces, so nothing needs a selling unit or a conversion at the till.

## A price is a decision, informed by the month report

What a cappuccino sells for is set by the street and by the café next door. What a kitchen ships at
is set by what the month report says it cost to bake. Neither is calculated by the system:
**the report informs the price and the owner sets it.**

## What a sale keeps

**The external price** on the line: what was sold, to whom, at what price. A later price change never
moves what was already sold. The material cost is on the stock movement the sale caused, not on the
line — see [stock_movements](../stock/stock-movements.md#a-movement-knows-its-amount).

## There is no planned cost

An earlier design carried a fixed *planned cost* per product beside the price. It was removed, because
the internal price does both jobs: it is fixed, revised from the month report, and has to exist
anyway — see [variance](../economics/variance.md).
