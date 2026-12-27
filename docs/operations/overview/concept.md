---
title: Concept
type: page
tags: [crew_system, operations, concept, economics, purpose]
sources: []
related: [_index.md, scope.md, ../_index.md, ../economics/_index.md, ../points/_index.md, ../organisation/tenancy.md, ../access/rights-and-roles.md, ../customers/cabinet.md, ../access/employees.md, ../staff/timesheet.md, ../economics/profit.md, ../points/point.md, ../../web/_index.md, ../transfers/shipment-and-receipt.md]
updated: 2026-12-07
stable: false
---

# Concept

## The question the system answers

**What does the organisation earn, and how does each point contribute to it.**

The organisation's net profit is the main figure and is exact. A point's profit comes in two
figures: an exact one before distribution and an estimate that also carries a share of the
organisation's shared costs — see [profit](../economics/profit.md). Decided 2026-11-20.

An operational system that records sales and stock can be built without answering it, and most are.
The result is a set of numbers that describe activity — how much was sold, what is on the shelf —
and say nothing about whether the business works. Deciding to open a second coffee shop, to close
one, to bake in-house or to buy from a supplier all need a different number, and that number is a
point's profit, read against the organisation's.

Everything here follows from putting that question first.

## Economics consumes every other area

Profit is not produced by an economics module. It is assembled from what the rest of the system
records:

| Component | Produced by |
|---|---|
| Revenue | Sales — to guests, to businesses, and to other points |
| Cost of goods sold | Recipes and stock, valued at what the goods actually cost |
| Labour | Shifts at the point, salaries charged to the point, and its part of absence pay — see [pay](../staff/pay.md) |
| Rent, utilities, acquiring, taxes, depreciation | The point's own costs |
| Losses | Shortages found by counts |

Two consequences follow, and both shaped the design.

**Selling belongs inside the system.** Without sales there is no revenue and nothing consumes stock.
An operational system that leaves selling to something else cannot calculate a point's profit and
cannot value what it holds.

**Staff are an economic subject, not an access-control subject.** An employee without a role and
recorded shifts removes what is usually the second largest cost of a coffee shop. A role carries pay
first and rights second, and an employee may never sign in at all — rights are a by-product of
employees existing in the system, not the reason they are there — see
[employees](../access/employees.md).

Order of work follows the dependency: points, then staff, then stock, then supply, then selling,
then economics. Economics is written last because it produces nothing of its own and only reads.

## An opinionated product

Crew System serves coffee businesses other than the one that builds it, and those businesses keep
the timesheet differently, settle a shortage differently and count cash differently. The product
does not follow them. **Where a practice differs between businesses, Crew System picks one and
applies it to all of them.** Decided 2026-09-19.

A setting is not a free way out of an argument. Each one turns a rule into two paths that both have
to be built, documented and kept working, and enough of them turn a product into a construction kit
with no opinion of its own. Deciding once is cheaper, and a business that disagrees with the
decision is a business this product does not fit.

The cost is named rather than hidden: a coffee shop taking most of its money in cash gets no till
reconciliation, and one that wants staff to record their own arrival gets a timesheet kept by the
manager instead. Those are not oversights — see [scope](scope.md#out-of-scope).

## Who uses it

| Person | What they do here |
|---|---|
| Owner | Sees the economics of every point and of the organisation, hires, sets prices and pay |
| Manager | Runs one or more points: schedule, timesheet, stock, receiving, the point's own costs |
| Staff | Sells, receives shipments, makes goods, counts stock; sees their own schedule and pay |
| Accountant | Sees all money everywhere and changes nothing |
| Customer | Holds a code, collects discounts, sees their purchase history |

## Clients

**Everything is the web in the first iteration.** Nothing is installed from a store — not the till,
not the back office, not the guest's cabinet.

| Surface | Who is at it |
|---|---|
| The till at a point | A tablet, authenticated as the point itself; nobody signs in |
| The back office | A person, signed in with Google or Apple |
| The guest cabinet | A guest, arriving by scanning a link. One cabinet for every network, under Crew's name — see [cabinet](../customers/cabinet.md) |

**The till requires a network.** A browser at a counter is the till, so a coffee shop whose internet
fails cannot sell at all. The trade is deliberate: a queue held on a device and sent later would
need order numbers issued away from the database, stock deducted twice and a way to resolve the
disagreement — and every one of those is a permanent complication bought against an outage that
insurance and a telephone hotspot also answer.

**The interface follows the rights, not a chosen mode.** One person may be a manager at one point
and behind the counter at another, or a manager in one business and an accountant in a second; what
they see is what they hold for the area they are looking at, evaluated the same way every access
check is — see [rights-and-roles](../access/rights-and-roles.md).

The guest cabinet deliberately does not place orders. A purchase by a guest and a sale at a till are
one event seen from two sides; modelling them as two things to reconcile creates a discrepancy that
never goes away — see [identification](../customers/identification.md).
