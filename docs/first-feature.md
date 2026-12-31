---
title: First Feature
type: page
tags: [crew_system, scope, staff, payroll, release]
sources: []
related: [operations/catalog/product-fields.md, operations/staff/pay-taxes.md, _index.md, _todo.md, operations/access/rights-and-roles.md, operations/access/employees.md, operations/access/memberships.md, operations/staff/pay.md, operations/staff/absence.md, operations/staff/calendar.md, operations/staff/timesheet.md, operations/economics/profit.md, operations/economics/month-close.md, architecture.md, deployment.md, operations/_todo.md, operations/access/audit.md, web/_index.md, operations/economics/costs.md, operations/economics/equipment.md, web/costs.md, operations/access/claude.md, web/claude.md, operations/catalog/_index.md, operations/stock/_index.md, operations/transfers/_index.md, web/catalogue.md, web/stock.md, operations/stock/conversion.md, operations/supply/restocking.md, operations/selling/tags.md, operations/catalog/consumables.md, operations/economics/point-economics.md, web/sales.md, operations/discounts/directory.md, web/economics.md]
updated: 2026-12-31
stable: false
---

# First Feature

The first thing built of Crew System: **organising the work of employees — shifts, salaries and
everything payroll is calculated from.** Decided 2026-12-03. The rest of the product follows on top
of it; the first release as a whole is still everything crew does today plus the new design — see
[_todo.md](_todo.md).

## In scope

| Area | What is built | Described in |
|---|---|---|
| **Organisations** | Registration by invitation, the owner as an employee, the vacation norm | [memberships](operations/access/memberships.md#registration_invitations), [organisations](operations/organisation/organisations.md) |
| **Points** | A point with its timezone and opening hours; the [order types](operations/points/capabilities.md) it works with, of which "shipment" and "to stock" are used so far | [points](operations/points/points.md) |
| **Users and employees** | Signing in, employees with and without a user, invitations, linking and unlinking | [users](operations/access/users.md), [employees](operations/access/employees.md) |
| **Roles and rights** | Roles that are also positions, with default pay; employees' roles with pay and points; the features below | [rights-and-roles](operations/access/rights-and-roles.md), [memberships](operations/access/memberships.md) |
| **Shifts** | One shift per point per day, defaults from the point's hours, plan as fact | [timesheet](operations/staff/timesheet.md), [shifts](operations/staff/shifts.md) |
| **Absences** | Paid and unpaid vacation, sick leave, the vacation balance, suggested amounts | [absence](operations/staff/absence.md) |
| **Events** | Name, time, address, participants | [events](operations/staff/events.md) |
| **Calendar** | An employee's shifts, absences and events | [calendar](operations/staff/calendar.md) |
| **Audit log** | A record of every write, with old and new values, read by the platform Administrator | [audit](operations/access/audit.md) |
| **Web** | The screens of all of the above, with navigation by rights | [web](web/_index.md) |
| **Payroll** | An employee's payroll in three parts, the organisation's, and each point's labour with shared costs distributed by working days | [pay](operations/staff/pay.md), [profit](operations/economics/profit.md#shared-costs-are-distributed-by-working-days) |
| **Costs and equipment** — added 2026-12-25 | One-off and recurring costs of a point or shared, equipment written off by the month, the report of what a month cost | [costs](operations/economics/costs.md), [equipment](operations/economics/equipment.md), [screens](web/costs.md) |
| **Claude** — added 2026-12-26 | A user connects Claude and asks about their organisation; it only reads, under the user's rights | [claude](operations/access/claude.md), [screens](web/claude.md) |
| **Taxes on pay** — added 2026-12-26 | The organisation's own list of average rates, in force from a month; the labour of a point and an employee's calculation with taxes | [pay-taxes](operations/staff/pay-taxes.md), [settings](web/organisation.md), [payroll](web/payroll.md#with-taxes) |
| **Catalogue** — added 2026-12-27 | One card for ingredients and products, a recipe with its quantity and time, the material cost and the production price, internal and external prices with their history | [catalogue](operations/catalog/_index.md), [screens](web/catalogue.md) |
| **Fields of a category** — added 2026-12-31 | Optional fields that a category gives its products, as the country of a coffee; the card of a category; search and filters by them in the catalogue and in balances; a new card made from a similar one | [product-fields](operations/catalog/product-fields.md), [screens](web/catalogue.md#a-category) |
| **Stock** — added 2026-12-27 | Balances of each point, [limits and restocking](operations/supply/restocking.md) (added 2026-12-29), supplies, [conversions](operations/stock/conversion.md) (added 2026-12-29), counts, requests, orders to stock and to ship, shipments between points, deliveries to a guest and their refunds; ingredients and a workshop's profit in the month report | [stock](operations/stock/_index.md), [supply](operations/supply/supply.md), [order](operations/selling/order.md), [refunds](operations/selling/refunds.md#any-completed-order-whole-or-in-part), [transfers](operations/transfers/_index.md), [month report](operations/economics/costs.md#ingredients-in-the-month-report), [screens](web/stock.md) |
| **Sales** — added 2026-12-30 | Guests' orders on site, to go and by delivery, paid when written; discounts and tags from the organisation's lists; refunds with a reason; consumables taken by the type of the order; sales and consumables in the month report | [a guest's order](operations/selling/order.md#a-guests-order), [tags](operations/selling/tags.md), [discounts](operations/discounts/directory.md), [consumables](operations/catalog/consumables.md), [refunds](operations/selling/refunds.md), [screens](web/sales.md) |
| **Economics of a month** — added 2026-12-31 | The profit of the organisation and of each point in one table, discounts by name, common costs by opening hours, the tax on revenue or on profit, the card fee; [VAT](operations/economics/point-economics.md#vat) from a chosen month, with a rate on supplies, costs, equipment and products | [point-economics](operations/economics/point-economics.md), [where a discount is counted](operations/discounts/bearers.md), [screens](web/economics.md) |

Features: `orgs`, `admins`, `audit`, `points`, `settings`, `roles`, `staff`, `shifts`, `absences`, `events`, `payroll`, `costs`, `claude`,
`catalog`, `stock`, `sales`, `purchasing`, `inventory`, `prices` — see
[rights-and-roles](operations/access/rights-and-roles.md#features-of-the-first-release).

## Out of scope

- **The month close.** No period is closed and nothing is frozen — see below
- **Customers with an account, loyalty programmes, businesses, an application for taking orders**
- **Bonuses.** They depend on profit, so they come after orders. Decided 2026-12-26
- **Devices.** Orders are taken by a signed-in employee; a tablet that sells as the point comes later

## Without a month close

The design assumes months that close and freeze what they read — see
[month-close](operations/economics/month-close.md). The first feature works without them:

- **The average for vacation pay** is taken over the 12 full calendar months before the vacation,
  not closed ones — see [absence](operations/staff/absence.md#the-amount-of-paid-vacation). The rule
  holds once closing exists, so nothing changes then
- **Nothing is frozen.** Payroll is recalculated when read, so correcting a shift in an old month
  changes that month's payroll. Every change is recorded in the [audit log](operations/access/audit.md), with its old and new
  values
- **An absence's amount is stored** and does not move when old shifts are corrected
- **Rules that refuse writes to a closed period** have no closed period to refuse; they start working
  when the close is built

## Done when

An owner registers an organisation, creates points with hours and roles with default pay, adds
employees — some never signing in — gives them roles at points, arranges shifts, records absences and
events, and reads for any month: each employee's payroll with its calculation, each point's labour,
the shared costs and their distribution, and the organisation's total.

With costs and equipment: the owner also enters what each point spends and the equipment that stands
there, and reads for any month what each point cost, before and after the shared costs.

With Claude: a user who holds the right connects Claude, asks about any of this in plain words and
gets the figures the web shows them; an owner sees whose Claude reads the organisation and
disconnects it.

With the catalogue and stock: the owner fills the catalogue with recipes and prices; a workshop enters supplies,
sees what it was asked for, makes it by orders and ships it; a coffee shop receives, counts and
delivers to guests; and the month report shows what each point used and what the workshop earned.

With sales: a barista takes an order on site or to go, with a discount and tags, is paid, completes it and refunds one when
needed; its ingredients and consumables leave stock; and the month report shows what each point sold.

With the economics of a month: the owner sets the tax and the card fee, and reads for any month the net profit of the organisation
and of each point, line by line, with what discounts took off by name.
