---
title: The Month Close
type: page
tags: [crew_system, operations, economics, period, close, report]
sources: []
related: [_index.md, profit.md, costs.md, variance.md, ../transfers/shipment-and-receipt.md, ../staff/timesheet.md, ../catalog/pricing.md, ../organisation/tenancy.md, ../stock/balances.md, ../stock/movements.md, ../../first-feature.md, ../points/points.md, ../../configuration.md, ../selling/refunds.md, ../selling/order.md, ../supply/supply.md, periods.md, ../stock/stock-movements.md, ../stock/inventory.md, ../stock/_index.md]
updated: 2026-12-27
stable: false
---

# The Month Close

The month closes automatically once its conditions are met, and produces the month report. Each
organisation closes its own month — see [tenancy](../organisation/tenancy.md).

## What the close reads

The material cost of the month is the sum of the amounts its stock movements carry — see
[movements](../stock/stock-movements.md#a-movement-knows-its-amount). The amount is written when the goods move, since
2026-12-27; no cost is carried in an order line, so there is one figure and one place it comes from. Goods taken
before their delivery was entered keep the last known price.

Full cost — materials plus labour, the point's own costs and the cost of selling through each
channel — is the report itself.

## Costs are confirmed by a person

Whether every cost of a month has been entered is not something the system can check. Recurring
costs are records and reach the month on their own; a one-off repair that nobody typed in is
invisible by definition.

So closing requires somebody to say the costs are complete — the manager for a point, the owner for
the organisation. It is a confirmation rather than a calculation, and the only close condition that
rests on a person's word.

The cost of selling is the exception that needs no confirming: it is calculated from the month's
takings at the same moment — see [costs](costs.md#the-cost-of-selling-is-calculated-not-entered).

## What freezes

Sales, movements, receipts, timesheets, costs and prices — everything the report reads.

## A correction is a document in the current period

An error found in May for April is corrected in May. Editing a closed period would mean last
month's profit changes after it was reported, and no report could be reproduced. Without this rule
the close guarantees nothing.

## Conditions, obstacles and the escape hatch

Automatic closing has one failure mode: the conditions are not met, the month does not close, and
nobody finds out until the problem is months old. Three things prevent it:

- **A date on which the system attempts to close** — the fifth of the following month, for instance
- **A visible list of obstacles**, by point, available before that date rather than after:
  outstanding shipments ([transfers](../transfers/shipment-and-receipt.md)), **costs not yet
  confirmed** (below), and **any negative
  balance**
  ([balances](../stock/balances.md)) — a business that has not entered its deliveries at the prices
  it paid has no economics worth reporting
- **A forced close**, held by the owner as a right. Otherwise one unconfirmed shipment in a distant
  point blocks the accounts indefinitely

Automatic closing is the norm; the manual one is an emergency exit that has to exist.

**Shifts are not an obstacle.** The planned time of a shift is its actual time unless the manager
corrects it, so a month never has a missing figure to wait for — see
[timesheet](../staff/timesheet.md). Removed 2026-11-20.

## The report is the product of the close

The month report does not change afterwards, and it is what a revision of prices is argued from —
see [variance](variance.md).
