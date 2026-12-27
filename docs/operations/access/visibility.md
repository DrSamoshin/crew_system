---
title: Money Visibility
type: page
tags: [crew_system, operations, access, visibility, cost, margin]
sources: []
related: [_index.md, rights-and-roles.md, ../economics/profit.md, ../catalog/pricing.md, ../staff/pay.md, ../staff/calendar.md, memberships.md, employees.md, ../staff/_index.md, ../staff/absence.md]
updated: 2026-12-18
stable: false
---

# Money Visibility

What a person may see about money is not a separate mechanism. It is the `view` right of the feature
that holds the figure, granted in a scope like every other right — see
[rights-and-roles](rights-and-roles.md). The rules below decide which feature a figure belongs to.

## Visibility is bounded by scope

A role bound to a point sees that point's figures and not the one down the road. The consolidation
of the organisation is an organisation feature, visible only through an organisation role —
otherwise the manager of one point knows the profit of the whole network.

## Price and cost live in different features

The sharpest line in the model. A barista **must** see the external price, because they charge it.
Cost and margin are closed to them.

**Revenue is not a secret; cost is.** Prices and revenue belong to selling; cost of goods, margin and
profit belong to economics. A role that sells holds the selling feature and not economics, so the
cost of every product is not in front of every member of staff — see
[pricing](../catalog/pricing.md).

## Pay is its own feature

**Who works where is `staff`; what they are paid is `payroll`.** A manager who arranges people at a
point sees their roles and their shifts, not their amounts. Seeing pay needs `payroll.view` in a
scope the employee's roles reach; at a point it shows that point's labour, at the organisation every
figure including shared costs. Decided 2026-12-03 — see
[rights-and-roles](rights-and-roles.md#features-of-the-first-release).

## An employee always sees themselves

Their own [calendar](../staff/calendar.md) — salary days, shifts with their amounts, absences and
events — their own pay calculation and their own vacation balance, whatever else they hold — see
[pay](../staff/pay.md), [absence](../staff/absence.md#the-vacation-balance).
