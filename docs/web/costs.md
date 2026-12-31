---
title: Costs and Equipment
type: page
tags: [crew_system, web, ui, economics, costs, equipment]
sources: []
related: [../operations/staff/pay-taxes.md, _index.md, payroll.md, organisation.md, design.md, languages.md, ../operations/economics/costs.md, ../operations/economics/equipment.md, ../operations/economics/profit.md, ../operations/access/rights-and-roles.md, ../first-feature.md, design/screens/economics/_index.md, stock.md, catalogue.md, sales.md, economics.md]
updated: 2026-12-31
stable: false
---

# Costs and Equipment

Three tabs of the Economics section beside [Payroll](payroll.md): **Month report**, **Costs** and
**Equipment**. What the figures mean is in [costs](../operations/economics/costs.md) and
[equipment](../operations/economics/equipment.md). Decided 2026-12-25.

The tabs are shown with `costs.view`, to change needs `costs.edit`, on the organisation or on a
point. The Economics section opens on Month report for whoever holds `costs`, and on Payroll
otherwise. A month is chosen at the top of Month report and Costs, as [any period](design.md#choosing-a-period), and is kept between the tabs.

## Month report

`/orgs/{org_id}/costs/report?month=2026-11`

- **Totals**: what the month cost, the points' own part, the shared costs
- **By point**: labour of the point, costs, equipment, the point's total, working days, share of
  shared costs, after distribution. The rule of the distribution is named under the table
- **Labour opens into take-home and taxes** while the month has a list of
  [taxes on pay](../operations/staff/pay-taxes.md); the labour itself is with taxes. The taxes are one
  sum: each by its name is in [Payroll](payroll.md#with-taxes). On a desktop a point's labour opens on
  hover or focus, on a phone the parts stand under it. The organisation's labour, shared pay included,
  is always shown in its two parts, under the month's cost. Decided 2026-12-27
- **With stock** the report gains Ingredients between labour and costs, and under it what the points earned so far, with the profit of a point that only makes goods —
  see [ingredients](../operations/economics/costs.md#ingredients-in-the-month-report) and the mock-ups "month report with
  ingredients". The figures of Ingredients
  and of what the points earned open nothing and are not shown as links: stock has no view by month yet. Decided 2026-12-28.
  Drawn 2026-12-27
- **With sales** the report has, for the organisation and for each point: **Sales to guests**, on the day they were paid, less refunds,
  and under it **Without a recipe** when there is any; **Internal income** for a point that sent goods to others; **Ingredients**,
  **Goods from own points** and **Consumables** as three lines among the costs. The organisation has neither Internal income nor Goods
  from own points. A line with nothing in it at any point is not shown. Mock-ups "month report with sales". Decided and drawn 2026-12-30
- **By category**: a row for each category with a cost that month and one for the write-off of
  equipment; a column for each point, for shared costs and a total. Labour is not in it
- **A figure opens what it is made of**: labour the month's payroll, a category the Costs tab filtered
  by it and the point, equipment the Equipment tab
- **A reader of one point** sees that point only: labour, costs, equipment and its total, by category
  too. No shared costs
- **Without `payroll.view`** there is no labour, and the totals are called "without labour"

## Costs

`/orgs/{org_id}/costs?month=2026-11&point=&category=`

- **The costs that reach the month**: name with its category and item of equipment, the point or
  Shared, when — "Monthly since 1 Mar 2025", with an end "Yearly, 1 Apr 2026 – 31 Mar 2027", one-off
  "12 Nov 2026" — the amount as entered, and what falls on the month. A total under the list
- **A card on a phone** names the point or Shared when more than one of them is shown, and not when the
  list is filtered to one. The amount as entered stands on it only when it differs from the month's
  part: "Yearly €1,200.00". Decided 2026-12-25
- **A point's name comes with the cost**, so whoever sees a cost sees where it is, with or without
  `points.view`. Decided 2026-12-25
- **Filters** by point, Shared among them, and by category
- **VAT beside the amount**, here, in Add equipment and beside the sale price in Take out of use, when the organisation pays it — see
  [where a rate is entered](../operations/economics/point-economics.md#vat)
- **Add cost**: one-off or recurring; name, category, point or Shared, equipment when there is one,
  amount, the date, and for a recurring one how often it repeats and an optional end. Choosing an
  item sets the point and locks it. The dialog says what a month will cost. For a closed point it asks for an end by the point's last
  day. The points offered are all those the reader may enter costs for, with or without
  `points.view` — see [costs](../operations/economics/costs.md#rights). Decided 2026-12-25
- **A row opens the cost**: Change from a date and End on a date for a recurring one, Correct and
  Delete for both. Correct and Delete say which months they recalculate
- **Categories** — a button beside the filters opens their own window, with `org.costs.edit`: the list
  with how many costs each has, New category, Rename, Hide, and Delete for one with no costs; hidden
  ones stand at the end, with Show again
- **While there is no category**, a cost cannot be added: the tab says to create a category first and
  offers to open the window; whoever has no `org.costs.edit` is told to ask for one. Decided
  2026-12-25

## Equipment

`/orgs/{org_id}/equipment` and `/orgs/{org_id}/equipment/{equipment_id}`

- **The list**: name, point or Shared, date bought, price, useful life, a month's write-off, what is
  left at the end of the last full month. [Show only out of use](design.md#patterns) shows those that are not used any more, alone
- **Add equipment**: name, point or Shared, date bought, price, useful life in months. The dialog says
  what a month will cost
- **The card**: the write-off — price, a month's part, written off, left, until when; the maintenance
  — the costs that name the item, with Add cost; where it stands and stood
- **Edit** corrects a mistake: name, date bought, price, useful life, where it stood and since when,
  and for an item out of use its date and sale price, or puts it back in use. The dialog names the
  months it recalculates
- **Move** to another point or to Shared from a date — needs `costs.edit` at both. A point with a
  closing date is not offered here nor in Add equipment — see
  [closing a point](../operations/economics/costs.md#closing-a-point). Decided 2026-12-26
- **Take out of use** on a date, with the price when it is sold. The dialog says what will be written
  off in that month and offers to end the item's recurring costs
- **Delete** while no cost names the item

## From a point's card

The [card of a point](organisation.md#points) links to its costs and its equipment, with `costs.view`
there: "Costs of the point" and "Equipment of the point" under its name. Decided 2026-12-25.

## Mock-ups

How they look — read with [design](design.md). Behaviour stays as described above.

- [economics costs add a cost desktop](design/screens/economics/economics-costs-add-a-cost-desktop.png)
- [economics costs add a cost phone](design/screens/economics/economics-costs-add-a-cost-phone.png)
- [economics costs add a cost with vat desktop](design/screens/economics/economics-costs-add-a-cost-with-vat-desktop.png)
- [economics costs add a cost with vat phone](design/screens/economics/economics-costs-add-a-cost-with-vat-phone.png)
- [economics costs categories desktop](design/screens/economics/economics-costs-categories-desktop.png)
- [economics costs categories phone](design/screens/economics/economics-costs-categories-phone.png)
- [economics costs desktop](design/screens/economics/economics-costs-desktop.png)
- [economics costs phone](design/screens/economics/economics-costs-phone.png)
- [economics equipment add equipment with vat desktop](design/screens/economics/economics-equipment-add-equipment-with-vat-desktop.png)
- [economics equipment add equipment with vat phone](design/screens/economics/economics-equipment-add-equipment-with-vat-phone.png)
- [economics equipment card desktop](design/screens/economics/economics-equipment-card-desktop.png)
- [economics equipment card phone](design/screens/economics/economics-equipment-card-phone.png)
- [economics equipment desktop](design/screens/economics/economics-equipment-desktop.png)
- [economics equipment phone](design/screens/economics/economics-equipment-phone.png)
- [economics equipment take out of use desktop](design/screens/economics/economics-equipment-take-out-of-use-desktop.png)
- [economics equipment take out of use with vat desktop](design/screens/economics/economics-equipment-take-out-of-use-with-vat-desktop.png)
- [economics month report choose a month desktop](design/screens/economics/economics-month-report-choose-a-month-desktop.png)
- [economics month report choose a month phone](design/screens/economics/economics-month-report-choose-a-month-phone.png)
- [economics month report desktop](design/screens/economics/economics-month-report-desktop.png)
- [economics month report phone](design/screens/economics/economics-month-report-phone.png)
- [economics month report with ingredients desktop](design/screens/economics/economics-month-report-with-ingredients-desktop.png)
- [economics month report with ingredients phone](design/screens/economics/economics-month-report-with-ingredients-phone.png)
- [economics month report with sales desktop](design/screens/economics/economics-month-report-with-sales-desktop.png)
- [economics month report with sales phone](design/screens/economics/economics-month-report-with-sales-phone.png)
- [economics month report with taxes desktop](design/screens/economics/economics-month-report-with-taxes-desktop.png)
- [economics month report with taxes phone](design/screens/economics/economics-month-report-with-taxes-phone.png)
