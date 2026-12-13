---
title: The Order
type: page
tags: [crew_system, operations, selling, order, numbering, payment]
sources: []
related: [_index.md, statuses.md, refunds.md, ../catalog/pricing.md, ../catalog/product.md, ../stock/movements.md, ../discounts/directory.md, ../customers/identification.md, ../economics/month-close.md, ../_todo.md, ../points/points.md, ../access/authentication.md, orders.md, ../catalog/product-point-prices.md, ../economics/costs.md, ../stock/stock-movements.md]
updated: 2026-09-20
stable: false
---

# The Order

## One document, three counterparties

| Counterparty | What it is |
|---|---|
| Guest | A sale at the counter |
| Business | B2B |
| Another point | An internal shipment |

The counterparty decides which price applies — each product carries one per channel at the point,
see [pricing](../catalog/pricing.md) — and which steps the order walks, see
[statuses](statuses.md). Nothing else about the document changes.

## Lines

A line snapshots the **name, the category and the price** at the moment it is placed, and carries a
count and a discount. A later change to any of them never moves what was already sold.

**The total is rounded per line, and the order is the sum of rounded lines** — not the rounding of a
sum:

```
line total = price x count x (100 - discount) / 100, rounded half up to 2 places
order total = sum of line totals
```

A discount comes from the directory and is never typed — see
[discounts](../discounts/directory.md).

## No cost in the order

A line carries what was charged, never what it cost. Material cost is calculated when the month
closes by walking that month's stock movements — see
[month-close](../economics/month-close.md#the-close-is-where-cost-is-calculated).

## Numbering

Per point, per day, assigned as the order is written. Two tablets at one point placing an order in
the same second must not receive the same number, so the number is taken inside the insert rather
than read and then written.

## Stock leaves when the order is placed

Placing an order deducts: the product itself if it is stored, or its recipe inputs if it is not —
see [products](../catalog/product.md#what-the-flags-decide). A deduction never fails: the last
batch goes negative and the sale goes through, see [balances](../stock/balances.md).

**An internal order is the exception.** Nothing moves when it is placed or dispatched; stock changes
at the receipt, because goods in transit belong to the point that sent them — see
[movements](../stock/movements.md#a-shipment-does-not-touch-stock-the-receipt-does).

## Payment

**One method per order**, recorded as a fact rather than tracked as a balance.

There is no deferred payment and no debt: the order records that a sale happened, and an invoice
that was never settled is the bookkeeper's business, not the system's. That removes receivables as
an area entirely.

An **internal order carries no payment at all** — nothing is settled between two points of one
organisation, and the money meets in the consolidated report, see
[profit](../economics/profit.md#revenue-does-not-sum-profit-does).

The method matters to economics because it costs something: acquiring, delivery and commission are
costs of selling through a channel. Where they live is not settled — see [_todo.md](../_todo.md).

## A customer is optional

A guest order may carry one, and most do not. The counter never looks anybody up: the till shows a
link to the order, and a guest who scans it attaches themselves — see
[identification](../customers/identification.md).
