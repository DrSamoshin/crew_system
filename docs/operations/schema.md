---
title: Schema
type: reference
tags: [crew_system, operations, schema, entities, postgresql]
sources: []
related: [catalog/product-fields.md, staff/pay-taxes.md, _index.md, _todo.md, organisation/organisations.md, organisation/organisation-incomes.md, points/points.md, staff/absences.md, staff/events.md, access/users.md, access/employees.md, access/memberships.md, staff/shifts.md, ../architecture.md, customers/loyalty-programmes.md, customers/_index.md, access/sessions.md, access/_index.md, selling/orders.md, selling/_index.md, catalog/product-point-prices.md, catalog/product-categories.md, catalog/recipe-lines.md, catalog/products.md, catalog/_index.md, discounts/discounts.md, discounts/_index.md, transfers/_index.md, organisation/_index.md, points/_index.md, economics/periods.md, economics/costs-tables.md, economics/_index.md, staff/_index.md, stock/stock-balances.md, stock/stock-movements.md, stock/_index.md, access/audit.md, access/claude.md, stock/inventories.md, transfers/shipments.md, supply/restocks.md, selling/tags.md, catalog/consumables.md, selling/order-transactions.md]
updated: 2027-01-01
stable: false
---

# Schema

Every table, in one list. Each one is described in the folder of the block that owns it, beside the
logic that justifies it.

**PostgreSQL.** Types in the entity documents are its own.

## Tables

| Table | Block | Holds |
|---|---|---|
| [organisations](organisation/organisations.md) | organisation | One coffee business, and the tenant boundary |
| [vacation_norms](organisation/organisations.md) | organisation | Vacation days per year, from when |
| [organisation_incomes](organisation/organisation-incomes.md) | organisation | A recurring income that is not the points' profit |
| [points](points/points.md) | points | A place where selling happens, what it may do, and when it works |
| [point_hours](points/points.md) | points | Weekly opening hours, from when |
| [users](access/users.md) | access | An account on the platform — sign-in, platform roles, a guest |
| [oauth_accounts](access/users.md) | access | The provider link that is the only identity key |
| [employees](access/employees.md) | access | Somebody working for one organisation, with a user or without |
| [roles](access/memberships.md) | access | A named set of rights on one level, and default pay — a role is also a position |
| [role_rights](access/memberships.md) | access | The rights in a role |
| [platform_assignments](access/memberships.md) | access | A user and a platform role |
| [employee_roles](access/memberships.md) | access | An employee holding a role, with their own pay, for a period |
| [employee_role_points](access/memberships.md) | access | The points a point role is held at: access and shifts |
| [invitations](access/memberships.md) | access | A link or code that links a user to an employee |
| [registration_invitations](access/memberships.md) | access | A link or code that creates an organisation |
| [audit_records](access/audit.md) | access | Every change: who, as whom, what it was before and after |
| [sessions](access/sessions.md) | access | A person signed in |
| [connections](access/claude.md#connections) | access | Claude let in by a user, and until when |
| [connection_organisations](access/claude.md#connection_organisations) | access | The organisations a connection reads |
| [authorisation_codes](access/claude.md#authorisation_codes) | access | A code Claude exchanges for tokens, once |
| [devices](access/sessions.md) | access | A tablet connected to a point, with its own role |
| [connection_codes](access/sessions.md) | access | Six digits that turn a tablet into a device |
| [shifts](staff/shifts.md) | staff | One point's working day |
| [shift_assignments](staff/shifts.md) | staff | An employee, a role and their time in a shift |
| [pay_tax_lists](staff/pay-taxes.md#pay_tax_lists) | staff | A list of taxes on pay, from which month |
| [pay_tax_rates](staff/pay-taxes.md#pay_tax_rates) | staff | One tax of a list: its name, rate and who pays |
| [absences](staff/absences.md) | staff | Paid or unpaid vacation or sick leave, with its amount |
| [events](staff/events.md) | staff | A work-related event: a name, a time, an address |
| [event_participants](staff/events.md) | staff | The employees taking part in an event |
| [products](catalog/products.md) | catalog | Everything a business handles |
| [product_categories](catalog/product-categories.md) | catalog | A flat list, used as a filter |
| [product_fields, category_fields, product_field_options, product_field_values](catalog/product-fields.md#tables) | catalog | Optional fields a category gives its products, and their values |
| [recipe_lines](catalog/recipe-lines.md) | catalog | What a product is made of |
| [product_consumables](catalog/consumables.md#product_consumables) | catalog | What goes with a product, by the type of the order |
| [product_point_prices](catalog/product-point-prices.md) | catalog | Its external and internal price at a point |
| [stock_balances](stock/stock-balances.md) | stock | A batch: a product at a point at a price |
| [stock_movements](stock/stock-movements.md) | stock | Every change to a balance, append-only |
| [inventories](stock/inventories.md) | stock | A count of a point's stock |
| [inventory_lines](stock/inventories.md#inventory_lines) | stock | What was found of one product |
| [stock_limits](supply/restocks.md#stock_limits) | supply | The minimum of a product at a point, and up to how much |
| [restocks](supply/restocks.md#restocks) | supply | What a point asked for at once, from nobody in particular |
| [restock_lines](supply/restocks.md#restock_lines) | supply | One thing asked for, and what was decided |
| [requests](transfers/shipments.md#requests) | transfers | Goods asked for by a point or a guest |
| [request_lines](transfers/shipments.md#request_lines) | transfers | What was asked, and how much |
| [shipments](transfers/shipments.md#shipments) | transfers | Goods leaving a stock for a point or a guest |
| [shipment_lines](transfers/shipments.md#shipment_lines) | transfers | What was sent and what was accepted; open ones are the reserve |
| [orders](selling/orders.md) | selling | Everything that is made: for a guest and into stock |
| [order_lines](selling/orders.md) | selling | What was sold, snapshotted, refunds included |
| [order_transactions](selling/order-transactions.md) | selling | Payments and refunds of guests' orders |
| [tags](selling/tags.md#tags) | selling | The organisation's own marks for orders |
| [order_tags](selling/orders.md#order_tags) | selling | Which orders carry a tag |
| [order_attach_codes](selling/orders.md) | selling | The code a till shows a guest to scan |
| [discounts](discounts/discounts.md) | discounts | The directory a till chooses from |
| [discount_rights](discounts/discounts.md) | discounts | Which rights an entry needs |
| [loyalty_programmes](customers/loyalty-programmes.md) | customers | Stamps: what counts and what it earns |
| [loyalty_entries](customers/loyalty-programmes.md) | customers | Accumulation as a ledger |
| [coupons](customers/loyalty-programmes.md) | customers | A one-time code and its discount |
| [cost_categories](economics/costs-tables.md) | economics | A flat list that makes a report readable |
| [costs](economics/costs-tables.md) | economics | One-off and recurring, of a point, of an item of equipment or shared |
| [equipment](economics/costs-tables.md#equipment) | economics | What was bought, for how much and for how long |
| [equipment_points](economics/costs-tables.md#equipment_points) | economics | Where an item stood, and when |
| [acquiring_rates](economics/costs-tables.md) | economics | What selling through a method costs |
| [periods](economics/periods.md) | economics | A month of an organisation, open or closed |

**One block has no tables**, because what it describes already exists as something else: a
supply **is** a movement ([supply](supply/_index.md#a-supply-has-no-table)). There is no `customers`
table either — a customer is a person, and the relationship is the orders
([loyalty_programmes](customers/loyalty-programmes.md#there-is-no-customers-table)).

## Conventions

- **Every table has an `id UUID PRIMARY KEY`**, link tables included: a natural key such as
  `(user_id, role_id)` is a `UNIQUE` constraint beside it, so the audit log names every row as
  `<table>/<id>` — see [audit](access/audit.md#the-payload). Decided 2026-12-13
- `created_at` and `updated_at` as `TIMESTAMPTZ` on every table
- **Money is `NUMERIC(_,2)`**, except in stock: a batch holds the price of a gram, six decimals, and a movement
  its amount, four — see [stock_balances](stock/stock-balances.md). Currency is one per deployment and comes from configuration, not
  from a column — see [organisations](organisation/organisations.md#currency-is-an-environment-setting)
- **Quantity is `NUMERIC(14,4)`**, carrying more decimals than money because a recipe may call for a
  fraction of a base unit — see [units](catalog/units.md)
- **A fixed set the code owns is a constant, not a table.** Rights and units are both strings
  validated on write; a table would be a copy of a source of truth living in the code — see
  [role_rights](access/memberships.md) and [products](catalog/products.md#units-are-constants-not-a-table)
- **Rows that anything else references are deactivated, never deleted.** A point, a product or an
  organisation that once appeared in an order stays for as long as the order does
- **A value that is both fixed and revised is a row with a period**, closed and reopened rather than
  edited: an amount changed in place would move months already reported. Where two such rows must
  not overlap, an `EXCLUDE` constraint over a `daterange` enforces it — see
  [employee_roles](access/memberships.md#employee_roles)
- **No table stores a token**, only a hash — see [sessions](access/sessions.md)
- **A movement is append-only**, and a mistake is another movement rather than an edit — see
  [stock_movements](stock/stock-movements.md)
- **A code with an expiry and one use is its own small table**, not a shared one with a kind and a
  polymorphic target: five of them exist — a tablet's connection code, an invitation, a
  registration invitation, an order's attach code and a coupon — and referential integrity is worth more than three saved tables
- **Nothing derived is stored.** No cost on an order line, no payroll, no vacation balance, no stamp counter, no month
  report: each is recomputed from rows that are themselves frozen. Where inputs cannot change, a
  stored summary would be safe — and that is the only case where it would be. One exception: a
  shift's start and end are stored and recalculated with its assignments, so a schedule lists
  without aggregating — see [shifts](staff/shifts.md). An absence's amount is not an exception: it is
  a payment decided on a date, not a value derived from other rows — see [absences](staff/absences.md)
- **A day is stored, not derived.** Anything a report reads by day keeps the point's business day as
  a column, resolved when the row is written, because deriving it later would re-decide it against
  whatever timezone the point has by then

## What writing tables surfaced

Three things the discussion never raised, all of them consequences of serving more than one
business:

- **Currency**, which turned out to be an environment setting — and with it a boundary of the
  product: one installation, one currency
- **A timezone on a point**, without which a day has no end and daily numbering, "today" and the
  month close all take the server's date
- **Configuration itself.** Currency is the first value to live outside the database, which is what
  prompted [configuration.md](../configuration.md) and the rule it carries for deciding where a
  value belongs
