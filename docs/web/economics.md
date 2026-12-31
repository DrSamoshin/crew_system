---
title: Economics of a Month
type: page
tags: [crew_system, web, ui, economics, profit, taxes, vat, discounts]
sources: []
related: [_index.md, costs.md, payroll.md, organisation.md, design.md, languages.md, ../operations/economics/point-economics.md, ../operations/discounts/bearers.md, ../operations/access/rights-and-roles.md, ../first-feature.md, design/screens/economics/_index.md, design/screens/settings/_index.md]
updated: 2026-12-31
stable: false
---

# Economics of a Month

**In the scope since 2026-12-31**, with [VAT](../operations/economics/point-economics.md#vat). What the organisation earned in a month and what each point did. It takes the place of the tables "By point"
and "What the points earned" of the [month report](costs.md#month-report), which holds until this is built. What each line means and
how it is counted is in [point-economics](../operations/economics/point-economics.md).

## Profit

`/orgs/{org_id}/costs/report?month=2026-11` — the first tab of Economics, called **Profit**

- **Four figures of the organisation** at the top: Revenue with what discounts took off, Expenses, Tax with its rate, Net profit with its share of
  the revenue
- **One table with the same lines for everybody**: the organisation in the first column, then a column for each point. The organisation stands
  first because it is counted first. [The columns need not add up](../operations/economics/point-economics.md#the-order-of-counting), and the screen says nothing of it. A thing that a line has nothing of is a dash
- **The lines, in groups**: sales at full price, discounts, refunds, **revenue**; internal income; ingredients, goods from own points,
  consumables, labour with taxes, costs, the card fee, equipment; **profit before common costs**; common costs, [VAT](../operations/economics/point-economics.md#vat) when the organisation pays it, tax; **net profit**. A line with nothing in it in
  any column is not shown
- **The column of the lines and the organisation stay in view** when there are more points than fit; the points scroll sideways
- **A loss is red**, with a minus
- **A figure opens what it is made of**: discounts [their list](#discounts), VAT that of sales and that from suppliers, labour the month's payroll, costs and equipment their tabs filtered by the
  point. The others open nothing
- **The name of a column opens it alone** — see [one of them](#the-organisation-or-a-point-alone)
- **Nothing stands under the table**: no notes, no date of the last count, no products taken at no price, no sum sold without a recipe. Decided 2026-12-31
- **Labour is with the taxes on pay**, those withheld and those paid on top: what the people cost. Take-home and taxes apart are seen in [Payroll](payroll.md#with-taxes)
- **Costs by category** is the second view, as [now](costs.md#month-report), with a row for the card fee beside that for equipment.
  Claude answers a question about a month by the same figures as Profit and Costs by category
- **On a phone** the organisation or a point is chosen over the list, the organisation first; its lines stand under one another
- **A reader of points** — with `costs.view` at some points and not at the organisation — sees a column for each point in their reach, down to Profit before common costs. There is no
  column of the organisation and no figures at the top. A point opens alone with the same lines. Decided 2026-12-31
- **Without `payroll.view`** nothing is shown from which pay could be worked out: of the figures at the top only Revenue, and the table ends at Equipment, without Labour, Profit
  before common costs, Common costs, Tax and Net profit. For a reader of points both rules hold. Decided 2026-12-31

## The organisation or a point alone

`…/report?month=2026-11&of={point_id}`, the organisation with `of=org`

The same lines in one column with **the share of the revenue** of each in percent. A point with no revenue and with internal income, as a workshop, has the shares
of its internal income, and the column says so. A dash stands wherever that is zero or below, under Net profit at the top as well. Decided 2026-12-31. **When the organisation pays
VAT** the sums are with it and the page says "with VAT"; there are no more columns for it.

## Discounts

Opened from the line Discounts: a drawer on a desktop, a page on a phone. For the organisation or for the point whose figure was pressed: each
discount by its name, in how many orders and on how many pieces it was given, the sum, its share of the sales at full price; the total. For the organisation also by
point. The largest sum first. A discount that was hidden or renamed since stands under the name it had in the orders.

## Settings

Three parts of the [settings](organisation.md#settings), `settings.view` to see and `settings.edit` to change. Each is in force from a month, has a history,
and moves no past month unless that month is chosen; then the dialog names the months it recalculates.

- **Tax**: Of revenue or Of profit, and the rate. With none or 0% the section says that profit is counted without a tax; 0% is how it is
  stopped from a month
- **VAT**: the organisation pays it or not, and the rate offered for new sums. **Only from a month to come**: the current and the past ones are not offered, and Delete stands
  only by one that has not begun. The dialog says from which month sums are entered with a rate and that the months before do not change. Decided 2026-12-31
- **Card fee**: a percentage of what guests paid by card. From its month the fee is not entered among the costs by hand, and the dialog says so

## Mock-ups

How they look — read with [design](design.md). Behaviour stays as described above.

- [economics profit desktop](design/screens/economics/economics-profit-desktop.png)
- [economics profit discounts desktop](design/screens/economics/economics-profit-discounts-desktop.png)
- [economics profit discounts phone](design/screens/economics/economics-profit-discounts-phone.png)
- [economics profit phone](design/screens/economics/economics-profit-phone.png)
- [economics profit the organisation with vat desktop](design/screens/economics/economics-profit-the-organisation-with-vat-desktop.png)
- [economics profit the organisation with vat phone](design/screens/economics/economics-profit-the-organisation-with-vat-phone.png)
- [settings tax and vat change the tax desktop](design/screens/settings/settings-tax-and-vat-change-the-tax-desktop.png)
- [settings tax and vat change the tax phone](design/screens/settings/settings-tax-and-vat-change-the-tax-phone.png)
- [settings tax and vat change the vat desktop](design/screens/settings/settings-tax-and-vat-change-the-vat-desktop.png)
- [settings tax and vat change the vat phone](design/screens/settings/settings-tax-and-vat-change-the-vat-phone.png)
- [settings tax and vat desktop](design/screens/settings/settings-tax-and-vat-desktop.png)
- [settings tax and vat phone](design/screens/settings/settings-tax-and-vat-phone.png)
