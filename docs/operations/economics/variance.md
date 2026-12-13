---
title: Variance
type: page
tags: [crew_system, operations, economics, variance, kitchen, volume]
sources: []
related: [_index.md, profit.md, month-close.md, ../catalog/pricing.md, ../points/point.md, ../transfers/shipment-and-receipt.md, ../_todo.md, ../selling/statuses.md, ../catalog/_index.md]
updated: 2026-09-19
stable: false
---

# Variance

## A producing point's profit is its variance

A kitchen ships at its internal channel price — a number fixed in advance and revised from the month
report. Its profit is therefore the difference between that price and what the work actually cost.

| Result | Meaning |
|---|---|
| Profit | Worked more cheaply than the price assumed |
| Zero | The price and the cost agree |
| Loss | Worked more expensively than the price assumed |

A kitchen's profit means nothing in absolute terms and everything as a signal. It answers the
question the product was built around: at what price should the kitchen ship, and is baking in-house
still worth it.

The benchmark is the price itself, not a second value kept beside it — see
[pricing](../catalog/pricing.md#there-is-no-planned-cost).

## The split that keeps it honest

The cost of one croissant depends on **how many were made**, because rent and a baker's wage are
fixed per month and only become a cost per unit after division.

So a kitchen that worked perfectly shows a loss when the coffee shops ordered half of what was
expected: the rent did not change and was spread over half the units. The month report therefore
separates:

- **Consumption variance** — materials cost more, waste, over-use against the recipe. The kitchen's
  responsibility
- **Volume variance** — fewer units produced than planned. Demand's responsibility, not the
  kitchen's

Without the split a manager answers for what they do not control, and the first decision taken from
such a report is wrong.

## Where the planned volume comes from

Internal orders. A coffee shop orders from a kitchen, the kitchen produces against those orders, and
the sum of them for a period is the plan — declared by the people who will sell the result rather
than guessed centrally.

No separate planning entity is needed, which is why treating an internal movement as an order
mattered beyond tidiness — see [transfers](../transfers/shipment-and-receipt.md).
