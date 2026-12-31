---
title: Equipment
type: page
tags: [crew_system, operations, economics, equipment, depreciation]
sources: []
related: [_index.md, costs.md, costs-tables.md, profit.md, ../points/points.md, ../staff/pay.md, ../../first-feature.md, ../../web/costs.md]
updated: 2026-12-26
stable: false
---

# Equipment

The list of what the business bought to work with — a coffee machine, a grinder, an oven — where each
item stands, and what it costs a month. Decided 2026-12-25, replacing "no asset register" of 2026-09-19:
an owner enters a price and a term as they are, instead of dividing them, and sees what an item has
cost with its repairs.

## An item

A name, the date it was bought, a price and a **useful life in months**. It stands at a point, or
belongs to no point and is **shared**: its costs are shared costs, distributed like the others — see
[profit](profit.md#shared-costs-are-distributed-by-working-days).

## The price is written off evenly

**The price is divided by the useful life**: a grinder at 2400 over 24 months costs its point 100 a
month. The first month is counted by calendar days from the date it was bought, and the last month
takes what is left, so the whole comes to the price exactly. There is no other method, and nobody
enters the write-off by hand.

After its useful life an item stays on the list and costs nothing more but its maintenance.

## An item moves with its costs

From the date of the move the new point carries the write-off for the months left and the costs that
name the item. Past months stay with the point they were charged to. A month divided by a move is
divided by calendar days; a cent left by the division goes as in
[rounding](../staff/pay.md#rounding), and a tie between a point and the shared place to the point.

An item is not added or moved to a point that has a closing date — see
[closing a point](costs.md#closing-a-point).

## Out of use

An item that breaks, is sold or is thrown away is taken out of use on a date.

- **The rest of the price is written off at once, in that month**, at the point where the item
  stands. The grinder above, broken after ten months, has cost 1000 and costs 1400 more in the month
  it broke. The loss is seen when it happens, and an item that is gone burdens no later month
- **A sale takes its price off the rest.** Sold for 500, the grinder costs 900 in that month. Sold
  for more than the rest, the difference lowers the costs of the month. When the organisation pays VAT the
  price has [a rate](point-economics.md#vat). Decided 2026-12-31
- **Its recurring costs are offered to end on the same date**; whoever takes it out of use may keep
  one running, such as a contract that cannot be left early

**The date it went out of use and the price it was sold for are seen by whoever sees the item**, with
`costs.view` where it stands, as the price it was bought for is. Decided 2026-12-26.

An item stays on the list after that, hidden by default. **An item entered by mistake is deleted**
while no cost names it; one with costs is taken out of use.

## A mistake is corrected

Everything about an item can be corrected with `costs.edit`, as a cost can: its name, the date it was
bought, the price, the useful life, where it stood and since when, the date it went out of use and
the price it was sold for. An item taken out of use by mistake is put back in use. Decided
2026-12-25.

- **The months it reached are recalculated**, and the dialog names them before saving
- **The dates stay in order**: bought, then the moves, then out of use. A date that breaks the order is
  refused with the one it meets
- **A correction is not a change.** An item that really moved is moved from a date; correcting its
  place says that it never stood where it was recorded

## Tables

`equipment` and `equipment_points` — see [costs-tables](costs-tables.md#equipment).
