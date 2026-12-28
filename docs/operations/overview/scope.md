---
title: Scope
type: reference
tags: [crew_system, operations, scope, non-goals, boundary]
sources: []
related: [../staff/pay-taxes.md, _index.md, concept.md, ../_index.md, ../_todo.md, ../points/_index.md, ../staff/_index.md, ../economics/_index.md, ../access/_index.md, ../customers/_index.md, ../organisation/_index.md, ../../_todo.md, ../customers/loyalty.md, ../organisation/tenancy.md, ../points/capabilities.md, ../economics/equipment.md]
updated: 2026-12-28
stable: false
---

# Scope

## In scope

Nine areas. Five of them defined the product; customers arrived during the design discussion, the
catalogue turned out to underlie the rest, and selling had to be inside the system for a point's
profit to exist at all.

| Area | What it covers | Documented |
|---|---|---|
| **Points** | Coffee shops and kitchens, what each is allowed to do, movement of goods between them | [points/](../points/_index.md), [transfers/](../transfers/_index.md) |
| **Access** | Signing in, rights, roles, what is visible about money | [access/](../access/_index.md) |
| **Staff** | Employees, roles with pay, shifts at points, absences, events, an employee's own calendar and pay | [staff/](../staff/_index.md) |
| **Stock** | Batches, movements, negative balances, inventory counts | [stock/](../stock/_index.md) |
| **Supply** | Goods arriving from outside; corrections | [supply/](../supply/_index.md) |
| **Economics** | Costs, variance, a point's profit, the organisation's profit, the month close | [economics/](../economics/_index.md) |
| **Customers and loyalty** | Customer records, the discount programme, identification at the till, the customer application | [customers/](../customers/_index.md), [discounts/](../discounts/_index.md) |
| **Catalog** | Products, recipes, units, prices | [catalog/](../catalog/_index.md) |
| **Selling** | One order for guests and into stock; statuses, payment, refunds | [selling/](../selling/_index.md) |

Access and permissions cut across all of them — see [access/](../access/_index.md).

## One deployment, many businesses

Crew System is used by coffee businesses other than the one that builds it. **An organisation is the
tenant boundary** — where one business ends and the next begins — and isolation is a predicate on
every query rather than a screen that hides things. Decided 2026-09-19.

What follows:

- Every row belongs to an organisation. A request that does not name one returns nothing rather than
  everything
- **Catalogues are per organisation** — products, categories, recipes and discounts belong to one
  business and are invisible to another
- **A point ships only to points of its own organisation**
- **The month closes per organisation**, on that organisation's own conditions, not on a schedule
  shared by all of them
- **A user exists above the tenant; an employee belongs to it.** The same human may work for two
  businesses as two employees linked to one user — see [employees](../access/employees.md)

## Out of scope

Crew System applies one practice to every business that uses it, rather than offering a setting for
each difference — see [concept](concept.md#an-opinionated-product). The entries below are therefore
decisions, not gaps waiting for an option.

| Not here | Why |
|---|---|
| Ordering ahead in the customer application | Deferred: it needs a payment provider and a pickup time, not a change to the model |
| A native customer application | A web cabinet: no store listing, no release cycle, and a guest arrives by scanning a link rather than by installing something |
| Per-network branding anywhere | One cabinet under Crew's name. A business does not get its name in a guest's browser |
| A till that sells without a network | A queue held on a device needs numbers issued away from the database and stock deducted twice, bought against an outage |
| A customer code, or search at the counter | The till shows a link to the order and the guest scans it; staff never touch customer identity |
| Cashback and points as currency | Points are a debt to the customer, and receivables were removed from both sides |
| Deferred payment and receivables | An order records that a sale happened; an unsettled invoice is the bookkeeper's business |
| Suppliers, purchase orders, delivery documents | A supply is a quantity and a price; the invoice in the folder says who brought it |
| Depreciation methods | [Equipment](../economics/equipment.md) is written off evenly over its useful life. The list itself was out of scope until 2026-12-25 |
| Calculating tax on the business | Taxes on pay are calculated from rates the owner names — see [taxes on pay](../staff/pay-taxes.md). Beyond them, rate, base and regime differ by country and by the form a business takes; the owner enters the amount |
| Cash reconciliation | Not described. A shift opens and closes by itself and counts no money, so reconciliation would be an action of its own — see [_todo.md](../_todo.md) |
| A dispute procedure for shipment discrepancies | A discrepancy report by point and by person is enough at this size |
| Editing a closed period | A correction is a document in the current period, never a change to the past |

## Shapes considered and rejected

Each of these was proposed during the design discussion and replaced by something simpler. They are
recorded so the same proposal is not made again from first principles.

**A planned cost beside the price.** A fixed per-product cost was carried so that internal shipments
could be priced from it and variance measured against it. The internal price does both jobs, is
revised from the same month report, and has to exist anyway — see
[pricing](../catalog/pricing.md). Removed with it: a discount that resolved to a rule instead of a
number, and a maintenance burden nobody would have carried.

**A point type as an enumeration.** `coffeeshop | kitchen | warehouse` breaks on the first kitchen
with a window for guests, and on the first coffee shop that sends a bag of beans to its neighbour.
Replaced by the orders a point works with — see [order types](../points/capabilities.md).

**A shift opened and closed on a device.** A shift is now an entity — one per point per day, with
each employee's own time — but it opens and closes by nothing: it exists while people are assigned to
it, and actions at a counter are not tied to it. An explicit open and close was proposed for cash
reconciliation and for marking actions, and dropped on 2026-11-20 — see
[timesheet](../staff/timesheet.md). It replaced the earlier shape of days and hours against a person
with no point, which could not say where labour was spent.

**Free-form discounts at the till.** A percentage typed by hand means any member of staff can sell
at any price. Discounts come from a directory; an exceptional discount is a new entry in it.

**Allocating overhead by revenue share or headcount, stored as a fact.** The organisation's shared
costs are distributed onto points — by working days, calculated when read and never stored — and the
point report keeps the exact figure before distribution beside the estimate after it. Decided
2026-11-20, see [profit](../economics/profit.md).

**One document for asking, making and moving.** Three quantities on a line and statuses for each would describe things that
happen at different times. They are three documents: a [request](../transfers/requests.md) wishes, an
[order](../selling/order.md) makes and is paid, a [shipment](../transfers/shipment-and-receipt.md) moves. Decided 2026-12-27; that a
shipment always belongs to an order, 2026-12-28.

**A reserve and a dispatch area as things of their own.** A second stock for goods waiting for a courier would need
movements and counts; a reserve in a table would repeat the lines of open orders. The first is the shipment's status, the
second is read from the orders — see [balances](../stock/balances.md#on-hand-reserved-available).
