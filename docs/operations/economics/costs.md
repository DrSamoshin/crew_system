---
title: Costs
type: page
tags: [crew_system, operations, economics, costs, depreciation, acquiring]
sources: []
related: [../staff/pay-taxes.md, _index.md, profit.md, month-close.md, ../organisation/income-and-costs.md, ../points/point.md, ../staff/pay.md, ../selling/order.md, ../access/rights-and-roles.md, ../organisation/organisation-incomes.md, ../points/_index.md, costs-tables.md, equipment.md, ../access/audit.md, ../../first-feature.md, ../../web/costs.md, ../stock/inventory.md, ../stock/_index.md, ../transfers/shipment-and-receipt.md, ../catalog/product-categories.md, ../supply/supply.md, ../stock/conversion.md, point-economics.md, ../catalog/consumables.md]
updated: 2026-12-30
stable: false
---

# Costs

Everything a point or an organisation spends that is not goods and not wages. Goods reach the
accounts through stock, wages through [pay](../staff/pay.md); what is left is here.

Being built since 2026-12-25 — see [first-feature](../../first-feature.md#in-scope). The [cost of
selling](#the-cost-of-selling-is-calculated-not-entered) waits for selling.

A cost belongs to **a point or to the organisation**, and which one is decided by substance rather
than convenience — see [income-and-costs](../organisation/income-and-costs.md). Rent of one coffee
shop is that coffee shop's; the bookkeeper is the organisation's. A cost of the organisation is a
**shared cost** and is distributed onto the points in the estimate after distribution — see
[profit](profit.md#shared-costs-are-distributed-by-working-days).

## One concept, two kinds

| Kind | What is entered | Example |
|---|---|---|
| **One-off** | a date and an amount | painting the walls, a repair, a fine |
| **Recurring** | an amount, how often it repeats, a start and, when known, an end | rent, 1200 every month from 1 April |

- **A recurring cost repeats every month, quarter, half-year or year.** The amount is entered as it
  is billed — insurance, 1200 a year — and the report spreads it evenly over the months: 100 in
  each. The report says what a month costs, not when the money leaves. Decided 2026-12-25
- **A month in which it starts or ends is counted by calendar days**, as a
  [salary](../staff/pay.md) is: rent of 1200 from 16 April is 600 in April. Decided 2026-12-25
- **A recurring cost is a record with a period of validity, never a setting.** Raising the rent from
  May is a change from a date and leaves April alone; a value read out of settings would rewrite
  every month already reported
- **A mistake is corrected or deleted**, and the months it reached are recalculated: no month is
  closed yet. Every change is in the [audit log](../access/audit.md). Once the
  [month close](month-close.md) exists, a closed month refuses it

## Before a point opens

**A point's costs and its equipment may be dated before it opens**, as its shifts may: the rent and
the renovation of a coffee shop not yet open are that coffee shop's in substance. Such a month shows
the point with its own costs and no working days, and so with no share of the shared costs. What
opening a point cost is then read from the point itself. Decided 2026-12-25.

## Closing a point

**A point is not closed while something would go on costing it**, as it is not closed while it has
shifts. Refused, and named one by one: recurring costs of the point that run past its last day, and
equipment that stands there. The costs are ended first; the equipment is moved to another point or
to the organisation, or taken out of use. Nothing is ended or moved by itself: a lease may have to be
paid for months after, and what is still owed is then entered as a shared cost. Decided 2026-12-25.

A closed point is not offered for a cost dated on or after its closing date.

**Equipment is not added or moved to a point that has a closing date**, whatever the date of the
addition or the move and whether the closing is past or still ahead: the item would be left standing
at a closed point. It is refused with the closing date named, and such a point is not offered. The
item goes to another point or is shared. Nor does a correction leave an item standing there after the
point's last day; a stay that ended by then may be corrected. Decided 2026-12-26.

**A cost forgotten before the closing can still be entered**, and a recurring one must then end by the
point's last day. Without an end, or with a later one, it is refused with that day named, whether it
is being added, changed or corrected: nothing sets the end by itself. Decided 2026-12-25.

## A cost may name equipment

A repair and a service contract are ordinary costs that name the [item](equipment.md) they are for.
There is no second kind of cost for equipment: rent has no equipment, and a point's costs would
otherwise have to be read from two places. Decided 2026-12-25.

**A cost that names equipment has no point of its own**: it is charged where the item is on that day.
When the item moves, its service contract moves with it, and past months stay where they were.

- **Not before the item was bought.** A cost that names an item starts on or after that date; a delivery
  paid in advance is entered on the date of purchase, or on the point without naming the item
- **After the item is out of use** a cost that still runs, such as a contract that cannot be left early,
  stays on the point where the item stood last: it was signed for that point. When that point is
  [closed](#closing-a-point), it is one of the costs to be ended first

Decided 2026-12-25.

## Categories

A flat list per organisation. A report line reading "costs 2400" answers nothing; the categories are
what make it readable. Decided 2026-12-25:

- **A category is created first, then the costs in it.** Every cost has one. A new organisation has
  none, and so has one registered before this feature: each names its own, in its own language, and
  a name is shown as it was entered
- **Added, renamed and hidden** with `org.costs.edit`; whoever enters costs of a point only picks from
  the list. A name is not repeated in an organisation, whatever its case. Renaming shows in past
  months too
- **Hidden, not deleted, once a cost has it**: it is no longer offered and stays on its costs. A
  category with no costs is deleted

The write-off of equipment is not a category: it is calculated, and stands on a line of its own.

## What a month costs

The report of a month, for each point and for the organisation. Decided 2026-12-25:

```
labour of the point, taxes on it included — see pay
  plus the point's costs
  plus the write-off of its equipment
= what the point costs before distribution    (fact)
  plus its share of the shared costs
= what the point costs after distribution     (estimate)
```

- **Shared costs** are the shared part of payroll, the organisation's costs and the write-off of
  shared equipment, distributed together by working days
- **It is the cost side of [profit](profit.md)**: [ingredients](#ingredients-in-the-month-report) join with stock, revenue
  with guests' orders
- **Each line is rounded to cents and a total is the sum of its lines** — see
  [rounding](../staff/pay.md#rounding). Nothing of the report is stored

## Ingredients in the month report

With the first release of stock the report gains what goods cost. Decided 2026-12-27:

```
labour of the point, taxes on it included
  plus ingredients
  plus goods from own points
  plus consumables
  plus the point's costs
  plus the write-off of its equipment
= what the point costs before distribution
```

**Consumables** — cups, lids, napkins — are a line of their own beside ingredients since sales: what orders took and what counts
found, see [consumables](../catalog/consumables.md). They are in every total. Decided 2026-12-30.

**Goods from own points** are what the point used of the goods other points sent it, a line apart from Ingredients — see
[between own points](#between-own-points).

**Ingredients** are the goods that left the point's stock for good in the month, at cost:

- shortages found by [counts](../stock/inventory.md), less surpluses. Until guests' orders exist this is the whole
  consumption of a coffee shop, so a month not yet counted shows nothing used, and the report says the date of
  the point's last count on or before the last day of the month, or "not counted yet"
- goods of completed orders delivered to guests, less what refunds returned
- what guests' orders took

Not in it: what an order to stock or a [conversion](../stock/conversion.md) turned into another product, and what a shipment moved to
another point — all are still in stock. Opening balances are not in it either.

**What the point earned stands apart, under the costs**, since it is not yet the point's whole income:

- **Internal income** — what orders sent to other points at internal prices, and **the profit on shipments** in it: that income less
  the cost of the goods
- **Sales to guests** — on site, to go and delivered, with the delivery price, as they were paid. Of them, sold without a recipe:
  a sum of its own: lines of completed orders that took neither goods nor ingredients, at what was paid, less refunds

The profit on shipments stands on the day the [order was completed](../selling/order.md#completing-an-order), sales on the day the
guest [paid](../selling/order.md#a-guest-pays-first), and a
[refund](../selling/refunds.md#a-refund-is-dated-the-day-it-happens) lowers them on its own day. Decided 2026-12-28.

**A point that works to stock and does not sell to guests on site or takeaway shows its profit at once**: what it earned less what it
costs, before and after distribution. Shipments and deliveries are all of a workshop's income, so the figure is
complete, and it says whether the workshop pays for itself and whether its internal prices are right. Which
points these are is known from their [order types](../points/capabilities.md). Decided 2026-12-27.

**Any other point shows its sales and no profit yet**, and so does the organisation: profit comes with the
[second stage](point-economics.md), once taxes are counted. Decided 2026-12-30.

### Between own points

Internal income of one point has a pair, the expense of another. Decided 2026-12-30:

- **The income** stands on the day the sender's order is completed
- **The expense** stands on the day the goods are used: sold, or found missing by a count. Until then they are
  stock of the point that received them, at the internal price
- **The organisation shows neither.** Its ingredients are the goods at what they really cost: the goods from own points, less
  the profit on shipments. What lies on a shelf at the end of a month makes the two differ a little, and evens out
- A [batch](../stock/stock-balances.md) and a movement remember that goods came from an own point. What a point makes or converts
  of them is its own: it is no expense on that day, and counts whole in Ingredients when it is sold or found missing. So nothing
  is counted twice. The organisation counts them at what they [really cost](point-economics.md#two-blocks-with-the-same-lines)

**Rights**: what the points earned is seen with `costs.view`, as the ingredients are. **The profit also needs
`payroll.view`** and is absent without it: a profit without labour looks better than it is. Decided 2026-12-27.

**Products taken at no price** are named for each point: in the note under the table on a desktop, on the point's card
on a phone.

**In the organisation's total the profit on shipments is taken off the goods.** A coffee shop's croissant is
used at 2.00, of which 0.80 stayed inside the organisation. Goods still on a coffee shop's shelf or on the way at the end of a month
carry that profit already counted; the difference is small, evens out from month to month and is not corrected.

## The benefit of each product

Decided 2026-12-27, for after the block of stock: **not in the scope of the first feature until it is drawn**.

**Two things are never mixed.** Profit is all income less all costs, and there is no income without a sale. The
production price, the internal and the external price and their markups only help to set a price: they say whether one
piece is worth making and selling. A workshop that sold three croissants in a month has a loss, and the croissant is no
less beneficial for it.

The month report gains a table by product, for information, under the profit of the point:

| Product | Sold | Production price | Price | Benefit of one | Income |
|---|---|---|---|---|---|
| Croissant | 1,200 | 0.98 | 1.10 | 0.12, +12% | 1,320.00 |

- **Sold** is what brought income: shipped to other points at the internal price, delivered or sold to guests at the
  external one. What was used in another product or lies in stock brought none and is not in the table
- **The benefit of one** is the price less the production price; for a product the point does not make, less what it
  was accepted or bought at
- **The table is not added up into a profit** and is not reconciled with it. The income column is the point's income
  from its products, the same as in its [profit](profit.md)

## Rights

One feature, `costs`, for costs and equipment together, on the organisation and on a point, as
`payroll` is — see [rights-and-roles](../access/rights-and-roles.md). Decided 2026-12-25:

| Right | Reach |
|---|---|
| `point.costs.view` / `.edit` | The costs of the points the role reaches and the equipment standing there. No shared costs and no shares of them |
| `org.costs.view` / `.edit` | Everything, shared costs and shared equipment included. `edit` also manages the categories |

**The labour line needs `payroll.view`** in the same reach. Without it the line is absent, and the
totals say that they are without labour.

**Whoever enters costs is offered every point they may enter them for**, with its closing date, with
or without `points.view`: the right to costs brings the names and closing dates of the points in its
reach, and nothing else about them. Decided 2026-12-25.

## Tax is an ordinary cost

Tax on the business — on its turnover or its profit — is meant here; the taxes on pay are calculated, from
rates the owner names — see [taxes on pay](../staff/pay-taxes.md). Its rate, its base and its regime differ by country and by the form a business takes, and Crew
System serves businesses in more than one. Calculating tax would be exactly the variation the
product refuses — see [concept](../overview/concept.md#an-opinionated-product). The owner enters the
amount like any other cost.

## The cost of selling is calculated, not entered

Acquiring and the like are a percentage of turnover rather than a fixed sum, so they are **held as a
rate per payment method and applied to the month's takings when it closes**. An order carries one
payment method, so the turnover to apply them to is already there — see
[order](../selling/order.md#payment).

The rate belongs to the **organisation**: it comes from a contract with a bank, unlike a price,
which is a local decision about a local market.

Calculated rather than entered, because a cost that has to be typed in twelve times a year for every
point is a cost that will not be typed in, and an unrecorded cost quietly inflates profit. The
consequence is accepted: a bank's actual invoice will differ from the calculation by small amounts.

The result is a line in the month report and is not stored as a cost record — it is derived, and a
derived figure kept as a fact is one that eventually disagrees with what it came from.
