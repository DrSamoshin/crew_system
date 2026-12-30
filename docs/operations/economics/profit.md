---
title: Profit
type: page
tags: [crew_system, operations, economics, profit, consolidation]
sources: []
related: [../staff/pay-taxes.md, _index.md, variance.md, costs.md, month-close.md, ../points/point.md, ../access/memberships.md, ../staff/shifts.md, ../overview/concept.md, ../organisation/income-and-costs.md, ../staff/pay.md, ../staff/absence.md, ../discounts/bearers.md, ../transfers/shipment-and-receipt.md, ../_todo.md, ../../first-feature.md, ../staff/timesheet.md, ../access/visibility.md, ../points/points.md, ../catalog/pricing.md, ../organisation/organisation-incomes.md, ../organisation/_index.md, periods.md, costs-tables.md, ../staff/_index.md, ../../web/payroll.md, equipment.md, point-economics.md]
updated: 2026-12-30
stable: false
---

# Profit

**The second stage after sales changes parts of this page**: common costs by working hours, taxes, VAT. See
[point-economics](point-economics.md).

**The organisation's net profit is the main figure.** It is exact, assembled from everything that
happened. A point's profit comes in two figures: an exact one before distribution and an estimate
after it. Decided 2026-11-20.

## A point's profit

```
revenue
  less cost of goods sold
  less labour of the point
  less the point's own costs
  less losses
= the point's profit before distribution        (fact)
  less its share of the organisation's shared costs
= the point's profit after distribution         (estimate)
```

Revenue is what guests paid, deliveries included, and the internal price of what went to other points
([pricing](../catalog/pricing.md)), on the day the [order](../selling/order.md#completing-an-order) is completed. Cost of goods comes from recipes and stock. Labour of the point, with the [taxes on it](../staff/pay-taxes.md), is the shifts worked at
it, its equal share of every salary charged to it, and its part of absence pay in proportion to
where each absent person earned ([pay](../staff/pay.md)). The point's
own costs — rent, utilities, acquiring, tax — are [costs](costs.md), with the write-off of its
[equipment](equipment.md).

**Before distribution is a fact.** It holds only what happened at the point, and decisions about the
point are made on it: a negative figure means the point does not pay for itself.

**After distribution is an estimate.** It answers whether the point also carries its part of the
shared infrastructure. It changes when the share changes — a fourth point opens and the divisor
moves — although nothing happened at the point, which is why it is never treated as a fact.

## Shared costs are distributed by working days

The organisation's shared costs — salaries of organisation roles, absence pay of employees who
earned at no point, and every cost of the organisation itself, such as marketing, accounting or an
office — are distributed onto points **in proportion to the days each point worked in the month**.
A point opened on the fifteenth carries about half a share; a kitchen carries a share like any other
point.

**A working day is a day inside the point's working period that its opening hours cover** — a
weekday with hours in the [point_hours](../points/points.md#point_hours) in force that day, between
[`opens_on` and `closes_on`](../points/points.md#a-point-works-within-a-period). Decided 2026-12-03,
in preference to days with a shift: the share is known before the schedule is filled. A point closed
for a repair keeps its share unless its hours are changed. Both the period and the hours have
history, decided 2026-12-13, so a change never moves the distribution of a past month.

Shares are rounded so that they add up to the cost distributed — see
[pay](../staff/pay.md#rounding).

**A month in which no point has a working day keeps its shared costs on the organisation**,
undistributed — no point is open yet, all are closed, or none has hours on any weekday. The
organisation's report shows them as a line of their own, the points carry none of them, and the
organisation's total still adds up to the cent. A cost before the first opening is the
organisation's, not a future point's. Decided 2026-12-15

The distribution is calculated when the report is read, the rule is named in the report, and nothing
of it is stored.

## The organisation's profit

```
the points' profit before distribution
  plus the organisation's own income
  less the organisation's shared costs
= the organisation's net profit
```

**Distributed shares never enter it.** It is built from the points' figures before distribution, so
a shared cost is counted once — at the organisation — and not again inside the points.

## Revenue does not sum, profit does

A kitchen's revenue is a coffee shop's cost. Adding up the revenue of every point counts internal
turnover twice and makes the business look larger than it is.

Profit adds up correctly without any adjustment: the kitchen's `+X` and the coffee shop's `−X`
cancel. Taking the points' profit before distribution as the organisation's income is therefore
arithmetically sound.

The consolidated report separates two figures that must never be added together:

- **External revenue** — sales and deliveries to guests
- **Internal turnover** — [shipments](../transfers/shipment-and-receipt.md) between points, shown on its own line

## Discounts never touch a point's profit

Every discount is borne by the organisation: the point records the sale at its external price, and
the difference appears as a marketing cost one level up, broken down by point so it stays visible.
See [bearers](../discounts/bearers.md).

## Exact over a month, approximate over a day

Hourly labour is exact for any day, because it comes from that day's shifts. A salary is a fixed sum
for a month, so a daily report either omits it or carries a notional share of it. Nothing is wrong
with either choice, but it is better known now than discovered in the first daily report.
