---
title: Operations
type: todo
tags: [crew_system, operations, todo]
sources: []
related: [catalog/product-fields.md, stock/_index.md, transfers/_index.md, catalog/_index.md, staff/pay-taxes.md, _index.md, ../_todo.md, access/users.md, access/employees.md, access/memberships.md, points/points.md, ../first-feature.md, staff/absence.md, staff/events.md, staff/calendar.md, staff/timesheet.md, staff/pay.md, economics/profit.md, catalog/pricing.md, economics/variance.md, staff/pay.md, customers/identification.md, access/rights-and-roles.md, schema.md, customers/cabinet.md, customers/loyalty-programmes.md, customers/_index.md, access/authentication.md, access/sessions.md, selling/orders.md, selling/refunds.md, selling/order.md, catalog/product.md, catalog/recipes.md, catalog/units.md, catalog/recipe-lines.md, catalog/products.md, transfers/shipment-and-receipt.md, supply/supply.md, organisation/tenancy.md, organisation/organisations.md, stock/stock-balances.md, stock/movements.md, stock/conversion.md, overview/scope.md, access/audit.md, economics/equipment.md, ../web/costs.md, access/claude.md, ../web/claude.md, transfers/requests.md, ../web/stock.md, ../web/catalogue.md, supply/restocking.md, economics/point-economics.md, selling/tags.md, catalog/consumables.md, discounts/directory.md, discounts/bearers.md, ../web/sales.md]
updated: 2026-12-31
stable: false
---

# Open Ideas & Tasks

## Blocks not yet described

The spine is complete. What is left sits outside it. Order of work is in
[_index.md](_index.md#order-of-work).


## Ideas for the next feature

Raised by the owner on 2026-12-25. Only what [first-feature](../first-feature.md#in-scope) names is
built now; the rest is under discussion.

- **The order** *(2026-12-25)*: costs and equipment first, as a feature of their own; the catalogue and
  stock after it, since they need far more. Costs and equipment need nothing new — a month then
  shows what each point costs, and profit waits for selling
- **Costs and equipment** — described and taken into the scope on 2026-12-25, see [costs](economics/costs.md),
  [equipment](economics/equipment.md) and their [screens](../web/costs.md)
- **Claude reads the system** — described on 2026-12-25 and taken into the scope on 2026-12-26,
  see [claude](access/claude.md) and its [screens](../web/claude.md). The Terms and the Privacy Policy are not
  waited for while the only organisation is the owner's own, and are before another one connects
- **Taxes on pay** — described on 2026-12-26, see [pay-taxes](staff/pay-taxes.md), and taken into the
  scope the same day: they do not wait for bonuses
- **Ingredients and stock, then orders and revenue, then bonuses** — the order the owner decided on
  2026-12-26. A bonus depends on profit, so it waits for the revenue that orders bring; it is taxed as the
  rest of the pay is
- **Sales to guests** *(2026-12-30)* — discussed with the owner and described: [a guest's order](selling/order.md#a-guests-order),
  [tags](selling/tags.md), [discounts](discounts/directory.md), [consumables](catalog/consumables.md), the right `sales`; screens in
  [sales](../web/sales.md). First stage of the block
- **The economics of the organisation and of a point** *(2026-12-30)* — the second stage, described in
  [point-economics](economics/point-economics.md): two blocks, common costs by working hours, the tax on revenue or on profit, VAT, the
  card fee. Drawn 2026-12-31, see [economics](../web/economics.md). In the scope since 2026-12-31, VAT
  included
- **Fields of a card by category** *(2026-12-31)* — a coffee's roaster, country, processing and roast as optional fields that a category gives its products, described in
  [product-fields](catalog/product-fields.md), drawn and in the scope since the same day
- **Filling consumables** *(2026-12-30)* — the owner names which cup and lid go with each drink; the first filling is done for them
- **Ingredients and stock** — discussed 2026-12-26 and described 2026-12-27: see [stock](stock/_index.md),
  [catalogue](catalog/_index.md), [supply](supply/supply.md), [order to stock](selling/order.md#an-order-to-stock),
  [requests and shipments](transfers/_index.md) and the [month report](economics/costs.md#ingredients-in-the-month-report).
  Drawn 2026-12-27: [catalogue](../web/catalogue.md), [stock](../web/stock.md). Gone through with the owner
  the same day. In the scope of [first-feature](../first-feature.md)
  since that day
- **Conversion of one ingredient into another** *(2026-12-29)* — raised by the owner while the catalogue was loaded: packs, beans
  by weight and coffee for drinks. Described in [conversion](stock/conversion.md) and in the scope since that day.
  A prompt to open a pack at the till was refused 2026-12-30: conversions stay in the stock, and counts put the rest right
- **Limits and restocking** *(2026-12-29)* — raised by the owner: how much should be in stock, and an order prepared by it. Described in
  [restocking](supply/restocking.md). **Left for later, over it**: suppliers and what is bought from each, what they sell in (a box of
  12 l), the text of an order to copy, prices and their comparison, the day goods are expected, one line from two sources
- **The benefit of each product in the month report** *(2026-12-27)* — described in
  [costs](economics/costs.md#the-benefit-of-each-product); next: mock-ups, then the scope
- **Left for after sales**: an application for taking orders, a guest's own request from a telephone with paying
  online, additions to a drink, selling to businesses, a write-off by hand,
  paying the courier at the door

## Gaps inside what is already written



- **A recipe has one output.** A roast yielding beans and loss is unmodelled — see [recipes](catalog/recipes.md#not-decided)
- **Nothing records who goods were bought from.** A supply carries no supplier, so the system cannot
  say where the money went or whether one roastery is cheaper than another. Deliberate until suppliers come with
  [restocking](supply/restocking.md#not-in-it-yet) — see
  [supply](supply/supply.md#there-is-no-supplier)
- **No traceability of lots.** A batch is keyed by price, so two deliveries at one price merge and
  neither a roast date nor an expiry can be answered. Deliberate, and worth revisiting only if the
  business starts needing it — see [balances](stock/balances.md)
- **Which actions need a specific person, and how they are identified** — telephone, PIN or tag.
  Also what staff recording their own arrival would need — see
  [authentication](access/authentication.md#a-point-device)
- **A bonus budget at the organisation.** Planned, and settled with the economics block — see
  [pay](staff/pay.md)
- **Cash reconciliation.** About 30% of takings are cash. A shift counts no money, so
  reconciliation would be an action of its own — see [timesheet](staff/timesheet.md#cash-reconciliation)
- **A discount entry names the rights it needs**, while rights are now only `view` and `edit` per
  feature. Settled with the discounts block — see [rights-and-roles](access/rights-and-roles.md#rules-carried-over)
- **How long a guest's name, telephone and address are kept** after a delivery. They are personal data of somebody
  with no account; settled with the Privacy Policy — see [delivery](transfers/shipment-and-receipt.md#delivery-to-a-guest)

## Open questions

- **Copying shifts or recurring shifts** — removed from the first feature on 2026-12-13; every assignment is arranged on its own. A recurring shift of an employee (weekdays and hours, made some weeks ahead as ordinary assignments) was designed and set aside — added when a coffee shop needs it

- **A job that removes old audit records.** Records are kept for good for now; a cleanup job may come later — see [audit](access/audit.md#how-long-records-live)


- **Whether provider accounts can be linked.** Signing in with Apple after Google produces a second
  person. A deliberate linking action would fix it; nothing merges by email, because Apple's private
  relay makes that unsafe — see [users](access/users.md)

- **Which operations are checked against a point's opening hours.** Selling is not one of them. The
  certain case is a pickup time for ordering ahead, which is deferred; whether anything described
  today should be refused outside hours is unanswered — see [points](points/points.md#hours-are-reference-data-checked-by-some-operations)

- **Whether a discount can reach a completed order.** Attaching a guest before completion applies
  discounts; after it, only history and stamps. Reaching back would break the rule that a completed
  order is not edited — see [identification](customers/identification.md)

- **A standing personal percentage on a customer.** Fits the same mechanism as stamps and coupons
  and was simply not taken — see [loyalty](customers/loyalty.md)

## Resolved

- **Where a discount is counted** *(2026-12-31)* — sales at full price, discounts, refunds and revenue stand in the organisation, counted first,
  and in each point; nothing is divided and a discount is no cost — see [bearers](discounts/bearers.md),
  [point-economics](economics/point-economics.md). Replaces "the organisation bears every discount" of 2026-09-19

- **Request, order, shipment** *(2026-12-28)* — a request is a wish; accepted, it becomes one order; only an order is paid, and
  its income stands on the day it is completed; a shipment belongs to an order and moves goods only — see
  [order](selling/order.md). Replaces shipments made from a request or from nothing, requests paid by a guest, and profit
  counted when goods are accepted (2026-12-27)
- **Stock** *(2026-12-27)* — an order makes, a shipment moves, a request asks; a point's order types replace its
  capabilities; stock moves when an order is completed; the reserve is read from open orders; a movement carries its amount; batches are walked by `created_at`; a recipe is written for a quantity —
  see [stock](stock/_index.md). Replaces an internal shipment as an order (2026-09-19) and the cost calculated at the
  month close (2026-09-19)

- **Shifts under every form of pay** *(2026-12-20)* — every working day is a shift, under any role,
  paid or not; a rate per shift joins the salary and the hourly rate, one form per role; a salary is
  fixed per month, reduced only by absences by calendar days, and charged to the points of its shifts
  in proportion to their number (equally when it had none); the weekly schedule of a salary and its
  table are removed, with no copying of a week instead — see [pay](staff/pay.md),
  [shifts](staff/shifts.md). Replaces "a salary has a weekly schedule" of 2026-12-13
- **A role is paid one way** *(2026-12-17)* — a salary or an hourly rate, never both, for a role's
  default pay and for an employee's role alike; a salaried manager who works shifts holds a second,
  hourly role. Replaces "a salary, an hourly rate, both or neither" of 2026-12-02. The code allows
  both today and follows with the UI update. The database is empty, so the checks are added as they are: no row is converted (2026-12-19) — see [pay](staff/pay.md),
  [memberships](access/memberships.md#employee_roles)

- **Planner's questions of 2026-12-13, fifth round** — salary hours are compared with a shift in the timezone of the shift's point; the calendar shows a `missed` shift beside the absence of its day — see [shifts](staff/shifts.md#shift_assignments), [calendar](staff/calendar.md)

- **Planner's questions of 2026-12-13, fourth round** — a `missed` assignment does not block an absence; nobody is in two places at once: assignments of an employee never overlap at any point (a database constraint on planned times), nor the hours of their salary schedule; copying a week and recurring shifts removed, added when needed — see [shifts](staff/shifts.md#shift_assignments)

- **Planner's questions of 2026-12-13, third round** — attendance on an assignment is a status (`scheduled`, `missed`) and marks (`late`, `left_early`), not a trick with times; an assignment refers to the employee and the role, the rate from the row in force on its day; a change never invalidates what is scheduled — it is refused, naming what is in the way; copying a week adds and skips what would be refused — see [shifts](staff/shifts.md#a-change-never-invalidates-what-is-scheduled)

- **Planner's questions of 2026-12-13, second round** — one audit record per operation with every changed row in `before`/`after`; sign-in, sign-out and accepting an invitation are recorded, a token refresh is not; the audit table keeps columns only for what it is searched by, the rest in the payload; the vacation balance is counted on a day — today in the calendar, the vacation's first day when one is added; no shift at a closed point, shifts before opening allowed; the first-steps checklist removed for now — see [audit](access/audit.md), [absence](staff/absence.md#the-vacation-balance), [shifts](staff/shifts.md#shift_assignments)

- **Planner's questions of 2026-12-13** — the audit log is protected by a trigger refusing `UPDATE`, `DELETE`, `TRUNCATE`; a person's tokens live 60 minutes and 30 days, the refresh token in an `HttpOnly` cookie, a reused one refused; an organisation role is offered organisation and point features; a deactivated organisation answers 404 to its employees; `employees.is_active` removed; invitations get `revoked_at` — see [audit](access/audit.md), [authentication](access/authentication.md#a-person), [employees](access/employees.md), [memberships](access/memberships.md#invitations)

- **Device roles and the catalogue of rights** *(2026-12-13)* — the `device` level is reserved until devices are in scope; the catalogue of the first feature is complete and closed — see [rights-and-roles](access/rights-and-roles.md#features-of-the-first-release)

- **When a point works, and its hours** *(2026-12-13)* — `opens_on` and `closes_on` replace `is_active`; opening hours live in `point_hours` with a period; working days are read from both as they stood on each day — see [points](points/points.md#a-point-works-within-a-period)

- **Vacation beyond the balance, and a change of the norm** *(2026-12-13)* — paid vacation beyond the balance is allowed with a warning; the norm has a period in `vacation_norms`, so a change counts from its date — see [absence](staff/absence.md#the-vacation-balance)

- **Rounding** *(2026-12-13)* — exact decimal arithmetic, half-up to cents only for shown and stored figures; an employee's total is the sum of rounded lines; a divided sum keeps every cent by the largest remainder — see [pay](staff/pay.md#rounding)

- **A salary for part of a month** *(2026-12-13)* — each row of a role is calculated on its own: schedule days inside its period, less absences, over the schedule days of the whole month — see [pay](staff/pay.md#part-of-a-month)

- **Who sets an absence amount** *(2026-12-13)* — `absences.edit` records the kind and dates, `payroll.edit` decides the amount; a sick leave waits for its amount; without `payroll.view` no amount is shown; a hand-changed amount survives a change of dates — see [absence](staff/absence.md#three-kinds)

- **Who manages points and settings** *(2026-12-13)* — features `points` and `settings` on the organisation level; an employee sees the points their roles are held at with no right; deactivating an organisation is the platform's, through `orgs.edit` — see [rights-and-roles](access/rights-and-roles.md#features-of-the-first-release)

- **Audit log** *(2026-12-13)* — every write operation, recorded in the same transaction: actor, employee, organisation, point, the `operationId`, the target and a JSONB payload of request, before and after. Append-only, read only by the platform Administrator, kept for good with personal data in the clear — see [audit](access/audit.md)

- **Users and employees** *(2026-12-03)* — a user is an account on the platform, an employee is
  somebody working for one organisation; `employees.user_id` links them and may be null. An
  invitation is written for an employee; the owner is an employee too. Replaces one `people` table —
  see [employees](access/employees.md), [users](access/users.md)
- **A role is also a position** *(2026-12-03)* — a role carries default pay; an employee's role
  carries their own pay, a period, a salary schedule and, for a point role, the points that decide
  access, where the salary is charged and where shifts may be worked. Several roles at one point are
  allowed. Giving a role is `staff.edit`, setting pay is `payroll.edit`. Platform and device roles
  carry no pay. Supersedes positions of 2026-11-20 and 2026-12-02 — see
  [memberships](access/memberships.md), [rights-and-roles](access/rights-and-roles.md)
- **Shift defaults and working days** *(2026-12-03)* — both come from the point's opening hours; the
  week template is removed — see [timesheet](staff/timesheet.md),
  [profit](economics/profit.md#shared-costs-are-distributed-by-working-days)
- **The first feature** *(2026-12-03)* — staff, shifts, salaries and payroll, without the month
  close; the vacation average is taken over full calendar months — see
  [first feature](../first-feature.md)

- **Absences** *(2026-12-02)* — paid vacation, unpaid vacation and sick leave on a person in an
  organisation, entered by a manager. They block shifts and reduce every salary by its schedule
  days. Paid vacation is suggested from average daily earnings over 12 months (full calendar months
  since 2026-12-03) and is
  editable; the amount is split across months by days and across points by where the person earned.
  A vacation norm on the organisation drives the balance — see [absence](staff/absence.md)
- **Pay on a person's position** *(2026-12-02)* — a salary, an hourly rate or both; a salary has a
  weekly schedule and is charged equally to the points on the person's position, or shared when it
  has none. Labour is counted at the organisation and charged to points — see
  [pay](staff/pay.md); the position itself is now a role, see above
- **Events and a person's calendar** *(2026-12-02)* — an event is a name, a time and an optional
  address, with participants and no money. The calendar shows salary days, shifts, absences and
  events and stores nothing — see [events](staff/events.md), [calendar](staff/calendar.md)

- **Shifts** *(2026-11-20)* — one shift per point per day, existing while people are assigned to it,
  each person with their own time. A week template gives default hours; the plan is the fact unless
  the manager corrects it. Actions at a counter are not tied to a shift — see
  [timesheet](staff/timesheet.md)
- **Positions and pay** *(2026-11-20)* — pay forms belong to positions, not to access roles; a person
  may hold several. Hourly labour is charged to the shift's point, a salary to the point on its
  position or shared — see [pay](staff/pay.md)
- **Profit** *(2026-11-20)* — the organisation's net profit is the main figure. A point has a profit
  before distribution (fact) and after it (estimate), with shared costs distributed by working
  days — see [profit](economics/profit.md)

- **Rights and roles** *(2026-11-19)* — three levels: platform, organisation, point. A right's
  prefix names what it acts on, the level a role is bound to says how far it reaches. Rights are
  `view` and `edit` per feature, `edit` includes `view`, and there are no special actions — control
  is the audit log. Nobody grants more than they hold. A new organisation has only a fixed Owner
  role. Closes the questions of right dependencies and of which presets hold the newer rights — see
  [rights-and-roles](access/rights-and-roles.md)
- **Devices** *(2026-11-19)* — a point may have several, each with a device role from a set separate
  from people's, holding only `point.*` — see [rights-and-roles](access/rights-and-roles.md#devices)

- **How somebody is invited into a business** *(2026-09-20)* — a link or a code that carries the
  area and the role, accepted by signing in. A bearer credential, because the invited person has no
  account to bind it to — see [memberships](access/memberships.md)

- **What each timezone governs** *(2026-09-20)* — only a point has one. A sale belongs to its
  point's day, the day to a month, and an organisation's month is the union of its points'. An
  organisation needs no timezone, because the close is attempted days away from any midnight — see
  [organisations](organisation/organisations.md#no-timezone-here)
- **Currency** *(2026-09-20)* — an environment setting rather than a column, and with it a boundary
  of the product: one installation serves one currency — see
  [organisations](organisation/organisations.md#currency-is-an-environment-setting)

- **Who took an order** *(2026-09-20, superseded 2026-11-20)* — an action on a device records the
  device and the time; who was working is read from shifts — see
  [authentication](access/authentication.md#who-was-at-the-counter)

- **How anybody signs in** *(2026-09-20)* — OAuth for people and guests with no passwords at all, a
  connection code for a tablet that becomes a point subject, and a guest identified by scanning a
  link the till shows. See [authentication](access/authentication.md)
- **The customer client** *(2026-09-20)* — a web cabinet instead of a native application, which also
  settles branding — see [cabinet](customers/cabinet.md)

- **A customer across organisations** *(2026-09-20)* — one platform identity, exactly as a member of
  staff exists above the tenant; participation in a programme is a record per organisation. The
  platform holds the identity, the organisation holds the relationship — see
  [identification](customers/identification.md)
- **Whose brand the cabinet carries** *(2026-09-20)* — Crew's, and nobody else's. Per-network
  branding was considered twice and dropped both times; one cabinet serves every network — see
  [cabinet](customers/cabinet.md)
- **Whether the till works without a network** *(2026-09-20)* — it does not. A queue held on a
  device would need numbers issued away from the database, stock deducted twice and a way to settle
  the disagreement — a permanent complication bought against an outage — see
  [concept](overview/concept.md#clients)
- **What a loyalty programme is** *(2026-09-20)* — stamps and coupons, both of them conditions on a
  discount. Cashback refused: points are a debt to the customer — see
  [loyalty](customers/loyalty.md)

- **Where the point's own costs live** *(2026-09-19)* — one cost record in three shapes, shared by
  points and the organisation, with depreciation as a recurring cost that ends. The cost of selling
  is calculated from a rate per payment method rather than entered — see
  [costs](economics/costs.md)

- **Who fills in the planned cost** *(2026-09-19)* — the question disappeared with the planned cost
  itself. The channel price is the benchmark, revised from the month report, and it has to exist
  anyway — see [pricing](catalog/pricing.md#there-is-no-planned-cost)
- **Where the planned volume comes from** *(2026-09-19)* — internal orders. The sum of what points
  order from a kitchen for a period is the plan — see [variance](economics/variance.md)
- **A shipment crossing a period** *(2026-09-19)* — cost and income stand together on the day the order is
  completed, and the goods enter the receiver's stock when accepted. Changed 2026-12-28, was: everything on receipt — see [movements](stock/movements.md#stock-moves-when-the-work-is-finished)
- **Whether a sale snapshots its cost** *(2026-09-19)* — it does not. Material cost is calculated at
  the month close by walking that month's movements, which is also correct when a delivery was
  entered late — see [month-close](economics/month-close.md#what-the-close-reads)
