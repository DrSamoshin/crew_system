---
title: Tenancy
type: page
tags: [crew_system, operations, organisation, multi-tenancy, isolation]
sources: []
related: [_index.md, ../access/users.md, ../access/employees.md, income-and-costs.md, ../points/point.md, ../access/rights-and-roles.md, ../overview/scope.md, ../_todo.md, ../customers/identification.md, ../access/authentication.md, ../access/_index.md, ../catalog/product.md, ../transfers/shipment-and-receipt.md, organisations.md, ../economics/month-close.md, ../overview/concept.md]
updated: 2026-12-07
stable: false
---

# Tenancy

Crew System is used by coffee businesses other than the one that builds it. **An organisation is the
tenant boundary** — where one business ends and the next begins. Decided 2026-09-19.

Isolation is a predicate on every query, not a screen that hides what it has already fetched.

## What follows

- **Every row belongs to an organisation.** A request that does not name one returns nothing rather
  than everything
- **Catalogues are per organisation.** Products, categories, recipes and discounts belong to one
  business and are invisible to another
- **A point ships only to points of its own organisation.** Movement across the boundary does not
  exist — see [transfers](../transfers/shipment-and-receipt.md)
- **The month closes per organisation**, on that organisation's own conditions rather than on a
  schedule shared by every tenant — see [month-close](../economics/month-close.md)
- **A user exists above the tenant; an employee belongs to it.** The same human may work for two
  businesses that both use Crew System: one [user](../access/users.md), two
  [employees](../access/employees.md), each owned by its organisation and invisible to the other —
  see [rights-and-roles](../access/rights-and-roles.md)

## Not decided

Registering an organisation — who may create one and what happens first — is undescribed, and so is
how the product charges for itself. Both are recorded in [_todo.md](../../_todo.md).
