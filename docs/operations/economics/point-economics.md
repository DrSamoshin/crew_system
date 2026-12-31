---
title: The Economics of the Organisation and of a Point
type: page
tags: [crew_system, operations, economics, profit, taxes, vat, distribution]
sources: []
related: [_index.md, profit.md, costs.md, month-close.md, ../selling/order.md, ../catalog/pricing.md, ../staff/pay.md, ../points/points.md, ../organisation/organisations.md, ../transfers/shipment-and-receipt.md, ../_todo.md, ../../web/economics.md]
updated: 2026-12-31
stable: false
---

# The Economics of the Organisation and of a Point

**The purpose is to understand how each point works, not exact bookkeeping.** Decided with the owner 2026-12-30.

**The second stage after sales: [drawn](../../web/economics.md) and [in the scope](../../first-feature.md#in-scope) since 2026-12-31, all but [VAT](#vat).** Until it is built, [costs](costs.md),
[profit](profit.md), [pay](../staff/pay.md) and [pricing](../catalog/pricing.md) describe what the system does. Where they
differ, this page says what replaces them.

## The order of counting

1. **VAT is taken out**, when the organisation pays it: every income and every expense is read without it
2. **The organisation first**: all income less all expenses, from everything its points did and what is common, then the tax. It is not put
   together from the points
3. **Then each point**: its own income and expenses, then its share of what is common

**The points need not add up to the organisation.** Each is counted by itself, to see how it works; it is economics and not bookkeeping. A workshop
has its profit when its goods are sent, and the organisation only when a guest buys them, so a croissant still on the shelf at the end of a
month is in one and not in the other. The difference is not shown and nothing is corrected by it. Decided 2026-12-31. In a month when no
point works, what is common stays with the organisation.

## Two blocks with the same lines

The section shows the organisation and each point apart, with the same lines:

| Line | At a point |
|---|---|
| Sales at full price | What was sold to guests on its day, at the prices before discounts |
| Discounts | What was taken off, opened by name — see [where a discount is counted](../discounts/bearers.md) |
| Refunds | On the day they were made |
| **Revenue** | What guests paid: the three lines above |
| Internal income | Goods sent to other points at internal prices, on the day the order is completed. Never added into revenue, and no tax is taken from it |
| Ingredients | What was used of what was bought or made here: orders, counts |
| Goods from own points | The same of what other points sent, at internal prices |
| Consumables | The same, a line of its own |
| Labour with taxes on pay | Shifts at the point and its part of common pay |
| Costs of the point | Rent, utilities, the card fee |
| Write-off of equipment | |
| **Profit of the point** | How the point itself works |
| Share of common costs | |
| Tax | |
| **Net profit of the point** | |

- **What is bought is an expense when it is used**, not when it is bought
- **Shipments between own points** are internal income of one and an expense of the other, see
  [costs](costs.md#between-own-points). The organisation sees neither

## Common costs go by working hours

**One rule for everything common**: the costs of the organisation, common pay, the write-off of common equipment and the tax on
profit are divided in proportion to the **hours each point worked in the month by its opening hours**. A point open 12 hours a
day carries more than one open 8. It replaces the division [by working days](profit.md#shared-costs-are-distributed-by-working-days).

**A salary still follows the shifts** worked under it — see [where a salary is charged](../staff/pay.md#where-a-salary-is-charged). With no shift that month, the salary
of a point role is divided between the points it is held at by their hours too, which replaces an equal share, and that of an organisation role is common.

## Taxes

A setting of the organisation, in force from a date, with its history; a change moves no past month.

| System | The tax |
|---|---|
| Simplified, without VAT | A rate of revenue less refunds |
| Simplified, with VAT | The same, of revenue without VAT |
| General, without VAT | A rate of the organisation's profit in the month, when it is above zero |
| General, with VAT | The same, all figures without VAT |

- **The tax on revenue is each point's own**, since revenue is
- **The tax on profit is counted for the organisation** and divided by working hours, as every common cost. A losing point may
  carry a part of it: its own line, Profit of the point, stands above and is not touched
- **Each month by itself**: nothing is carried from month to month
- The rates are entered by the organisation. Which pairs the law allows is not checked

## VAT

**Decided, not in the scope yet**: the forms where a rate is entered are not drawn. Until then there is no setting of VAT, and every sum is
counted as entered.

Shown only when the organisation pays it. **Every line of income and expense then holds three figures: the sum with VAT, the
rate and the sum without it.** The sum is entered as on the receipt, the rate of the organisation is offered and may be changed on
the line; no rate means the seller charged no VAT. A product may have a rate of its own for its sales. Pay has no VAT.

**VAT to pay, approximately**: VAT of sales less VAT of supplies, costs and equipment. It is shown apart and is in nobody's
profit. The system fills in no declaration.

## The card fee

**A percentage in the organisation's settings**, in force from a date. It is counted from what guests paid by card, at the point
where they paid, and stands among the costs of the point. From that date the fee is no longer entered by hand.

## The internal price

**Set by hand at the point that makes the thing, without taxes; what is above the production price is the profit of the
workshop.** A workshop needs a profit in its own economics, so the price is not equal to the production price. The production
price and the markup over it stand beside it as now. The screens carry no explanation of it.

## Sold without a recipe

The report names the sum sold of products with no recipe: their ingredients are not known, so the profit looks better than it is.
