---
title: Operations
type: topic-index
tags: [crew_system, operations]
sources: []
related: [_todo.md, schema.md, ../_index.md, overview/_index.md, organisation/_index.md, points/_index.md, access/_index.md, staff/_index.md, catalog/_index.md, stock/_index.md, supply/_index.md, selling/_index.md, transfers/_index.md, discounts/_index.md, customers/_index.md, economics/_index.md, overview/concept.md, overview/scope.md]
updated: 2026-12-02
stable: false
---

# Operations

Running a coffee business: the places where selling happens, the people who work there, the goods
that move between them, and the money that results.

## The shape in one page

**A point is the unit of economics.** A coffee shop and a kitchen are the same kind of thing with
different capabilities: both hold stock, both sell, both carry costs, both produce a profit. A
kitchen sells to other points instead of to guests, and its profit says whether it works
efficiently.

**An organisation owns points and the resources that belong to none of them** — staff who serve the
whole network, marketing, accounting. It takes the points' net profit as income, carries its own
income and costs on top, and is also the boundary between one business and the next.

**Economics consumes every other area.** Revenue comes from sales, cost of goods from recipes and
stock, labour from timesheets, and the rest from the point's own costs. Nothing in the system exists
that the month report does not eventually read.

## Schema

[schema.md](schema.md) lists every table and the conventions they follow. Each table is described in
the folder of the block that owns it. **Every block now has its tables**, and three of them turned
out to need none.

## Blocks

A folder per block, documents inside. A block stands apart from its neighbours where it can be
decided without reopening them; the ones that cannot be isolated say so.

| Block | Holds | Status |
|---|---|---|
| [overview](overview/_index.md) | Purpose, audience, scope, rejected shapes | described |
| [organisation](organisation/_index.md) | Tenant boundary, the organisation's own income and costs | described, **tables written** |
| [points](points/_index.md) | The point as the unit of economics, capabilities instead of types | described, **tables written** |
| [access](access/_index.md) | Users and employees, signing in, roles that are also positions, money visibility | described, **tables written** |
| [staff](staff/_index.md) | Payroll and cost attribution, shifts, absences, events, an employee's calendar | described, **tables written** |
| [catalog](catalog/_index.md) | The product and its two flags, recipes, units, prices per channel | described, **tables written** |
| [transfers](transfers/_index.md) | Shipment, receipt, losses in transit | described, **and needs no tables** |
| [discounts](discounts/_index.md) | The directory, channels, who bears a discount | described, **tables written** |
| [selling](selling/_index.md) | One order for every counterparty, statuses, payment, refunds | described, **tables written** |
| [customers](customers/_index.md) | Identification by order link, loyalty, the web cabinet | described, **tables written** |
| [economics](economics/_index.md) | Profit, variance, costs, the month close | described, **tables written** |
| [stock](stock/_index.md) | Batches, movements, negative balances, inventory | described, **tables written** |
| [supply](supply/_index.md) | Goods arriving from outside, and how a mistake is corrected | described, **and needs no tables** |
| production | Turning products into products by recipe | described inside [catalog](catalog/recipes.md) and [stock](stock/movements.md), with [its table](stock/productions.md) in stock |

A folder is created when its block is described, so an absent folder means absent content rather
than an empty shell. What is missing and why it matters is in [_todo.md](_todo.md).

## Order of work

The connected spine, strictly by dependency:

```
catalog -> stock -> production -> supply -> selling -> economics
```

**The spine is complete.** Production needed no block of its own — a recipe and a movement describe
it entirely.

Every block is described and the month report is calculated entirely from what is written down.
What is left is listed in [_todo.md](_todo.md). Ordering ahead in the customer application is
deferred on payments.

## Design status

The material here records the design discussion of 2026-09-19. Entities, API contracts and interface
documents are not written yet. They follow once the logic settles, so a table is not rewritten after
every conversation.
