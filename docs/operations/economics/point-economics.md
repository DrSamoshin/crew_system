---
title: The Economics of the Organisation and of a Point
type: page
tags: [crew_system, operations, economics, profit, taxes, vat, distribution]
sources: []
related: [_index.md, profit.md, costs.md, costs-tables.md, month-close.md, ../selling/order.md, ../catalog/pricing.md, ../staff/pay.md, ../points/points.md, ../organisation/organisations.md, ../transfers/shipment-and-receipt.md, ../_todo.md, ../../web/economics.md, ../../web/stock.md, ../stock/stock-balances.md, ../stock/stock-movements.md, ../stock/balances.md, ../selling/order-transactions.md]
updated: 2027-01-01
stable: false
---

# The Economics of the Organisation and of a Point

**The purpose is to understand how each point works, not exact bookkeeping.** Decided with the owner 2026-12-30.

**The second stage after sales: [drawn](../../web/economics.md) and [in the scope](../../first-feature.md#in-scope) since 2026-12-31, [VAT](#vat) included.** Until it is built, [costs](costs.md),
[profit](profit.md), [pay](../staff/pay.md) and [pricing](../catalog/pricing.md) describe what the system does. Where they
differ, this page says what replaces them.

## The order of counting

1. **Every income and every expense is read with VAT**, and [VAT](#vat) is an expense of its own, when the organisation pays it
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
| Labour with taxes on pay | The people of the point: its shifts and the salaries charged to it. At the organisation all pay together, common pay too |
| Costs of the point | Rent, utilities, the card fee |
| Write-off of equipment | |
| **Profit of the point** | How the point itself works |
| Share of common costs | Its part of common pay and of the other costs of the organisation, by working hours. At the organisation only the other costs, since its pay stands in Labour |
| VAT | When the organisation pays it: that in the revenue less that in the expenses — see [VAT](#vat) |
| Tax | |
| **Net profit of the point** | |

- **What is bought is an expense when it leaves the stock** — sold, or found missing by a count — not when it is bought. One rule for
  everything, bought or received from an own point, for the points and for the organisation. Confirmed 2026-12-31
- **What was bought in a month and what is left in stock** are no part of the economics: they stand on [Balances](../../web/stock.md#balances), where the goods are.
  Decided 2026-12-31
- **Shipments between own points** are internal income of one and an expense of the other, see
  [costs](costs.md#between-own-points). The organisation sees neither
- **The organisation counts goods from own points at what they really cost the point that made them**, on the day they leave the stock of the one that
  received them: a croissant made for 0.53 and sent at 1.15 is an expense of 1.15 at the coffee shop and of 0.53 at the organisation. So goods received
  from an own point keep both prices. It replaces taking the month's profit on shipments off the goods used. Goods received before this is built have
  one price and are counted the former way. **What is made or converted of such goods keeps what they really cost too**: dough made for 1.20 and
  sent at 2.00 is 1.20 at the organisation also when it is sold as a bun. **Goods lost on the way** between two points, sent and not accepted, are an expense of the organisation at
  their real cost, among Ingredients, on the day of the refund. The sender has the same 0.53 among its own Ingredients on the day its order is completed, against its internal
  income. Decided 2026-12-31

## Common costs go by working hours

**One rule for everything common**: the costs of the organisation, common pay, the write-off of common equipment and the tax on
profit are divided in proportion to the **hours each point worked in the month by its opening hours**. A point open 12 hours a
day carries more than one open 8. It replaces the division [by working days](profit.md#shared-costs-are-distributed-by-working-days).

**A salary still follows the shifts** worked under it — see [where a salary is charged](../staff/pay.md#where-a-salary-is-charged). With no shift that month, the salary
of a point role is divided between the points it is held at by their hours too, which replaces an equal share, and that of an organisation role is common.
An absence of somebody with no earnings in the averaging period is divided the same way. When none of the points has opening hours in the month, equally.

**[Payroll](../../web/payroll.md) goes over to hours together with the economics**, so one month never shows two shares of one cost. What an employee is paid does not
change, only where it is charged. Decided 2026-12-31.

## Taxes

A setting of the organisation, in force from a date, with its history; a change moves no past month.

| System | The tax |
|---|---|
| Simplified, without VAT | A rate of revenue less refunds |
| Simplified, with VAT | The same, of revenue without VAT |
| General, without VAT | A rate of the organisation's profit in the month, when it is above zero |
| General, with VAT | The same, after the line VAT |

- **The tax on revenue is each point's own**, since revenue is
- **The tax on profit is counted for the organisation** and divided by working hours, as every common cost. A losing point may
  carry a part of it: its own line, Profit of the point, stands above and is not touched
- **Each month by itself**: nothing is carried from month to month
- **The rate is from 0 to 100, with two decimals, in force from a month; 0 stops the tax from that month** and moves no month before. A second change for the same month
  replaces the first; deleting one entered by mistake lets the one before it go on, as with [taxes on pay](../staff/pay-taxes.md). The card fee works the same way. Each
  has its own table, a row for each month of a change; that of the card fee replaces [acquiring_rates](costs-tables.md#acquiring_rates). Decided 2026-12-31
- The rates are entered by the organisation. Which pairs the law allows is not checked

## VAT

**In the scope since 2026-12-31.** An organisation that does not pay VAT sees nothing of it but the setting, and every sum is counted as entered. Pay has no VAT.

**Every sum is with VAT, everywhere, and says so**: prices, the stock at cost, Bought this month, the material cost, the production price, markups, the lines of the
economics, Costs and Equipment. No screen has columns with and without it. Decided 2026-12-31, replacing three figures on every line.
In Stock it is said at [three sums](../../web/stock.md#balances), to everyone who sees them.

**In the economics VAT is a line of its own among the expenses, beside the tax**:

```
VAT = VAT in the revenue − VAT in the expenses of the same month
```

- The expenses are those that stand in the lines above, so the VAT of goods counts in the month they are used, and that of equipment by the month's write-off. A coffee
  machine bought in January does not make January better
- Sold for 12,000 with 2,000 of VAT in it, used goods for 3,600 with 600: the line is 1,400 and the profit 7,000, the same as 10,000 less 3,000 without VAT
- **At a point** it is counted of its own revenue and expenses, and of its share of common costs. A workshop has expenses with VAT and no revenue, so its line is a plus. **Between own points
  there is no VAT**: the internal price has none
- **The line opens what it is made of**: VAT of sales and VAT from suppliers
- Costs by category, the discounts and the totals of Costs and Equipment are with VAT too, so each meets the figure it is opened from
- It is an estimate for the profit, not a declaration: what is to be paid is for the accountant
- A batch and a movement keep the VAT in their price; two supplies at one price with different rates are two batches

**Where a rate is entered.** Decided 2026-12-31. The field VAT stands beside the sum and only when the organisation pays VAT on the date of the
entry; the organisation's rate is in it from the start and is typed over when the seller has another. It is a number from 0 to 100 with two decimals, not a list;
**0 means no VAT**, and the hint says so. The sum is entered with VAT, as on
the receipt, and under it stands the VAT in it.

- **A supply** and the price of a batch; **a cost**, one-off or recurring; **equipment**, when bought and when sold: the VAT in the price of a sale is added to
  VAT of sales, and the whole price is taken off the rest of the write-off
- **A product**: the rate of its sales, on its card, the same at every point. The same field; while it is not changed it is the organisation's rate and follows it. The field is there as soon as VAT is set, even
  from a month to come, so the rates are filled in before the first sale with VAT. An order keeps the rate of each of its lines, so
  a later change moves no past sale; a discount and a refund go by the rate of their line, a delivery by the organisation's
- **A recurring cost** entered before the organisation paid VAT has no rate: it is counted whole until it is ended and entered anew with one

**An organisation may start to pay VAT later, and what was counted before stays as it was.** Decided 2026-12-31:

- The setting is in force **from the first day of a month**, with its history, as the tax is: a month is counted wholly with VAT or wholly without it
- **The months before are read by the setting they had**: no VAT is taken out of them, and no figure of theirs moves
- **What was entered before has no rate and gets none**: supplies, costs and equipment keep their sums. Goods bought before and used after are an
  expense at the whole sum paid for them, and so is the write-off of equipment bought before
- **It starts, stops and changes its offered rate only from a month to come**, never from the current one or a past one, so no month is ever mixed. Deleting is offered
  only while the month has not begun; after that VAT is stopped from a month to come

## The card fee

**A percentage in the organisation's settings**, in force from a month. It is counted from what guests paid by card, at the point
where they paid — the card [payments](../selling/order-transactions.md) — and stands among the costs of the point. From that month the fee is no longer entered by hand. **A refund does not lower
it**: the bank keeps the fee of what was paid. Decided 2026-12-31.

## The internal price

**Set by hand at the point that makes the thing, without taxes; what is above the production price is the profit of the
workshop.** A workshop needs a profit in its own economics, so the price is not equal to the production price. The production
price and the markup over it stand beside it as now. The screens carry no explanation of it.

## Sold without a recipe

The ingredients of a product with no recipe are not known, so its sales make the profit look better than it is. The economics does not say so: nothing stands under its
table. Decided 2026-12-31.
