---
title: Costs
type: page
tags: [crew_system, operations, economics, costs, depreciation, acquiring]
sources: []
related: [_index.md, profit.md, month-close.md, ../organisation/income-and-costs.md, ../points/point.md, ../staff/pay.md, ../selling/order.md, ../access/rights-and-roles.md, ../organisation/organisation-incomes.md, ../points/_index.md, costs-tables.md]
updated: 2026-09-19
stable: false
---

# Costs

Everything a point or an organisation spends that is not goods and not wages. Goods reach the
accounts through stock, wages through [pay](../staff/pay.md); what is left is here.

A cost belongs to **a point or to the organisation**, and which one is decided by substance rather
than convenience — see [income-and-costs](../organisation/income-and-costs.md). Rent of one coffee
shop is that coffee shop's; the office is the organisation's. Nothing is distributed from one to the
other.

## One record, three shapes

The shapes differ only in how a month's amount is arrived at.

| Shape | What is entered | Example |
|---|---|---|
| **One-off** | a date and an amount | repairing a machine, a fine |
| **Recurring** | a monthly amount and a start | rent, 1200 from 1 April |
| **Recurring with an end** | a monthly amount, a start and an end | a grinder at 2400 spread over 24 months |

A recurring cost is **a record with a period of validity, never a setting**. Raising the rent from
May leaves April alone; a value read out of settings would rewrite every month already reported.

## Depreciation without an asset register

The third shape is all that is needed for it. A grinder bought for 2400 becomes a recurring cost of
100 a month for twenty-four months, entered by the person who bought it.

There is no asset entity, no useful-life table and no depreciation method. What the machinery would
have bought is the thing the third shape already delivers: a new point does not show a catastrophe
in its first month and a false paradise in the twenty-three that follow.

## Categories

A flat list per organisation — rent, utilities, acquiring, tax, depreciation, repairs, supplies. A
report line reading "costs 2400" answers nothing; the categories are what make it readable.

## Tax is an ordinary cost

Its rate, its base and its regime differ by country and by the form a business takes, and Crew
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
