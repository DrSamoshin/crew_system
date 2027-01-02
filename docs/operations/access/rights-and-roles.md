---
title: Rights and Roles
type: page
tags: [crew_system, operations, access, rights, roles, permissions]
sources: []
related: [../catalog/product-fields.md, ../staff/pay-taxes.md, _index.md, claude.md, memberships.md, employees.md, users.md, ../staff/pay.md, ../../first-feature.md, visibility.md, authentication.md, sessions.md, ../organisation/tenancy.md, ../discounts/directory.md, ../staff/absence.md, ../staff/events.md, ../_todo.md, ../../architecture.md, ../../deployment.md, ../../_todo.md, ../selling/refunds.md, ../discounts/bearers.md, ../transfers/shipment-and-receipt.md, ../supply/supply.md, ../economics/costs.md, ../stock/inventory.md, ../stock/balances.md, ../overview/concept.md, audit.md, ../points/points.md, ../organisation/organisations.md, ../../web/platform.md, ../../web/_index.md, ../../web/organisation.md, ../stock/_index.md, ../transfers/_index.md, ../catalog/_index.md, ../transfers/requests.md, ../../web/catalogue.md, ../../web/stock.md, ../stock/conversion.md, ../supply/restocking.md, ../selling/order.md, ../../web/sales.md, ../../web/economics.md]
updated: 2027-01-02
stable: false
---

# Rights and Roles

Access is evaluated on three levels — the platform, an organisation and a point — with one
mechanism. A right says **what** it acts on; the level a role is bound to says **how far** it
reaches. Decided 2026-11-19.

**A role is also a position.** The same "Barista" says what an employee may do and what they are
paid by default, so a business keeps one list rather than two with the same names. Decided
2026-12-03, replacing pay on separate positions — see [memberships](memberships.md#roles).
Organisation and point roles are held by an [employee](employees.md); platform roles by a
[user](users.md).

## Three levels

| Level | What it is | Its roles |
|---|---|---|
| **Platform** | Crew itself: every organisation, the platform's own shop and news | Base, Administrator |
| **Organisation** | One business, the tenant boundary | Owner, plus roles the organisation creates |
| **Point** | One coffee shop or kitchen — the smallest unit of management | Roles the organisation creates |

**A point is the smallest unit access is granted on.** Roles for points are defined once per
organisation and given to an employee on a list of points, so ten coffee shops share one "Barista"
role rather than holding ten copies that drift apart at the first edit.

**Devices hold roles of their own.** A tablet at a counter is a subject separate from any person,
and its roles are a separate set — see [Devices](#devices).

## Rights

- **A right is a constant in the code**, never a table — see [memberships](memberships.md#a-right-is-a-constant-not-a-table)
- **Its prefix names what it acts on:** `point.`, `org.` or `platform.`
- **Rights are `view` and `edit` per feature.** A feature is an isolated area such as stock,
  employees or economics: `point.stock.view`, `point.stock.edit`, `org.staff.edit`
- **`edit` includes `view`.** This is the only dependency between rights
- **There are no special actions inside a feature.** Refunding or
  confirming a receipt are covered by the feature's `edit`. Control comes from the [audit log](audit.md),
  which records who did what — not from splitting a feature into finer rights

The list of features is assembled block by block, as each block's rights are described.

### Features of the first release

The [first feature](../../first-feature.md) — staff, shifts, salaries and payroll — needs these:

| Feature | Levels | `view` | `edit` adds |
|---|---|---|---|
| `orgs` | platform | Organisations of the platform | Registration invitations, deactivating and reactivating an organisation |
| `admins` | platform | The platform's administrators | Appointing and removing one — never oneself, never the last |
| `audit` | platform | The [audit log](audit.md) of every organisation; the reading is itself recorded | — no `edit` exists |
| `points` | org | Every point of the organisation: address, hours, timezone | Creating a point, changing it and its hours, closing it |
| `settings` | org | The organisation's name and settings | Changing them, the vacation norm, the taxes on pay, the tax, VAT and the card fee among them |
| `roles` | org | Roles, their rights and default pay | Creating and changing roles |
| `staff` | org, point | Employees and the roles they hold, without amounts | Creating employees, giving roles at default pay, invitations, unlinking a user |
| `shifts` | point | The point's schedule | Arranging shifts, correcting actual times |
| `absences` | org | Absences of employees, without amounts | Recording vacation and sick leave: kind and dates |
| `events` | org | Events | Creating events and choosing participants |
| `payroll` | org, point | Pay of employees and payroll figures in the scope | Personal salary and hourly rate, absence amounts |
| `costs` | org, point | Costs, equipment and what a month cost, in the scope | Entering costs and equipment; on the organisation, shared costs and categories too |
| `claude` | org, point | Connecting [Claude](claude.md), which then reads the organisation under the user's other rights | — no `edit` exists |

### Stock and the catalogue

Come with the first release of stock. Decided 2026-12-27:

| Feature | Levels | `view` | `edit` adds |
|---|---|---|---|
| `catalog` | org | Products, categories, recipes | Changing them |
| `stock` | point | Balances and reserves, supplies, [conversions](../stock/conversion.md), orders to stock, what the point asks for and what comes to it — quantities | Entering a supply, converting one ingredient into another, making and completing an order to stock, asking for goods, receiving |
| `sales` | point | The requests to the point, its orders for guests and for other points, what leaves it, and what guests brought | Accepting and declining requests, taking orders and payment, choosing discounts and tags, completing, sending, refunding. Added 2026-12-30, other points 2027-01-01 |
| `purchasing` | point | The [restock requests](../supply/restocking.md) of the point and what was decided | Deciding them, setting limits. Added 2026-12-29 |
| `inventory` | point | Counts and their differences | Counting and applying |
| `prices` | point | Costs, batch prices, internal prices, sums between points | Setting external and internal prices, correcting a batch's price |

- **A barista receives goods and sees no costs**: `stock.edit` without `prices.view`. Every sum of cost is then
  absent. A supply asks its price of whoever enters it, and an external price is known to everybody
- **Whatever a point does for somebody else is `sales`**, for a guest and for another point, so a cook of a workshop needs it too. Orders for other points were `stock` until
  2027-01-01; no role gets a right by itself. It shows how much is available of what is ordered, and no balances
- **Selling is `sales`, apart from `stock`**: a barista sells and refunds without a right to enter supplies or see balances. What an
  order takes leaves stock by itself. Selling and refunding are one right; costs are not seen with it. The lists of discounts and
  tags are settings, `settings.edit`. Decided 2026-12-30
- **Asking for goods is `stock`, deciding where they come from is `purchasing`**: one person buys for every point, and a barista
  does not order in the name of the business. Decided 2026-12-29
- **Counting is a feature of its own**, since it writes a shortage off with nobody on the other side. One person
  with the right counts and applies. Confirmed 2026-12-29
- **A conversion is `stock`, not `catalog`**: it moves balances of one point, and a barista who opens a pack must not get the
  right to change the recipes of the organisation. Decided 2026-12-29
- **Whoever works with a point's stock reads the names, units, categories and [fields](../catalog/product-fields.md)** they need, and the names of the other points,
  without `catalog.view` or `points.view`
- **The ingredients in the [month report](../economics/costs.md#ingredients-in-the-month-report)** are seen with `costs.view`

Constants: `org.catalog`, `point.stock`, `point.sales`, `point.purchasing`, `point.inventory`, `point.prices`, each with `view` and `edit`.

**The catalogue of the first feature is complete** — every right constant there is, each with `view`
and `edit` except `audit` and `claude`, which have `view` only. Decided 2026-12-13, `costs` added
2026-12-25, `claude` 2026-12-26:

| Level | Constants |
|---|---|
| Platform | `platform.orgs`, `platform.admins`, `platform.audit` |
| Organisation | `org.points`, `org.settings`, `org.roles`, `org.staff`, `org.absences`, `org.events`, `org.payroll`, `org.costs`, `org.claude` |
| Point | `point.staff`, `point.shifts`, `point.payroll`, `point.costs`, `point.claude` |

A `point.*` right in an organisation role reaches every point of the organisation, so there is no
`org.shifts`. **A new right appears only with the documentation of the feature that needs it.** What it is called and
what it says of itself in the role editor is in [organisation](../../web/organisation.md#what-a-right-says-of-itself).

**The task that adds a right also gives it to those who hold every right**: a migration writes it to the
platform Administrator and to the Owner of every existing organisation, or nobody could grant it. Roles an
organisation set up itself are not changed. Decided 2026-12-27.

- **Giving a role and setting pay are different rights.** A manager who arranges people need not
  decide what they are paid — see [memberships](memberships.md#writing-an-assignment-checks-the-assigner)
- **`payroll` at a point** shows the labour of that point and the pay of employees whose roles reach
  it; at the organisation, everything including shared costs — see [pay](../staff/pay.md)
- **The list of [taxes on pay](../staff/pay-taxes.md)** is a setting: seen with `org.settings.view`,
  changed with `org.settings.edit`. The amounts of tax are seen with the payroll and the month report.
  Decided 2026-12-26
- **`costs` at a point** shows and changes the costs of that point and the equipment standing there, and
  no shared costs. The labour line of the month report also needs `payroll` — see
  [costs](../economics/costs.md#rights). Decided 2026-12-25
- **Points and settings are organisation features.** A point's hours decide its working days and so
  its share of shared costs, which a point manager must not set for their own point; the vacation
  norm changes every employee's balance. **Deactivating an organisation** stops a whole business and
  belongs to the platform, through `orgs.edit`. Decided 2026-12-13
- **An employee sees the points their roles are held at** — name, address, hours — with no right at
  all; `points.view` is for seeing every point of the organisation
- **Absences and events are organisation features** because an employee's absence and an event
  belong to no single point
- **An employee always sees their own calendar and pay** with no right at all — see
  [visibility](visibility.md)

### Money is a feature like any other

What a person may see about money is the `view` right of the feature that holds it — selling shows
prices and revenue, economics shows cost and margin. There is no separate visibility mechanism —
see [visibility](visibility.md).

## Roles and scope

A role belongs to one level and may hold rights of its own level or below. Where it is bound decides
how far those rights reach:

| Role bound to | May hold | Reaches |
|---|---|---|
| Points P1…Pn | `point.*` | Those points only |
| An organisation O | `org.*`, `point.*` | O and **every point of O**, including points created later |
| The platform | `platform.*`, `org.*`, `point.*` | Every organisation and every point |

So `point.stock.edit` in an organisation role means stock at every point of that organisation, and
the same right in a point role means stock at the points that role is held at. A point role is held
at a list of points, and the same list decides where its salary is charged and where the employee
may work shifts under it — see [employee_role_points](memberships.md#employee_role_points).

**A role grants only while it is valid.** An employee's role has a period; outside it the role grants
nothing.

**Rights add up and never subtract.** An employee with a point role and an organisation role holds
the union. There are no denying rights: a point role cannot narrow what an organisation role grants.

## How it is checked in code

One function answers every access question: **does this subject hold right X on resource Y**.

```go
// each right knows what it acts on
var catalogue = map[string]Level{
    "point.shifts.edit":  Point,
    "org.staff.edit":     Org,
    "platform.orgs.edit": Platform,
}

// a resource and everything above it: point -> its organisation -> platform
func scopes(target Resource) []Scope {
    switch t := target.(type) {
    case Point:
        return []Scope{t, t.Org, Platform}
    case Org:
        return []Scope{t, Platform}
    default:
        return []Scope{Platform}
    }
}

func can(subject Subject, right string, target Resource) bool {
    for _, s := range scopes(target) {
        for _, role := range subject.rolesAt(s) {
            if role.has(right) {
                return true
            }
        }
    }
    return false
}

// a service operation starts with the check
if !can(subject, "point.shifts.edit", point) {
    return ErrNotFound
}
```

- **Roles are loaded once per request**, right after authentication, and the check runs in memory. A
  changed role is seen from the next request
- **A signed-in user's roles** are their platform roles, plus the valid roles of their employee in
  the organisation they are acting in, each bound to the organisation or to its listed points. A
  user who is neither an employee of an organisation nor holds a platform role holds nothing in it
- **The check sits at the start of every service operation**, not in the router and not in the
  interface. A client receives its effective rights only to hide what it cannot do
- **A resource outside the subject's access answers 404, not 403**, so the existence of another
  business's data is not disclosed
- **Saving a role validates it** — every right exists in the catalogue, and none sits above the
  role's level

The shape is common practice. Google Cloud IAM binds a role on a resource and lets it reach
everything beneath, with permission names that never encode the level
([resource hierarchy](https://docs.cloud.google.com/iam/docs/resource-hierarchy-access-control)).
GitHub lets an organisation role carry repository permissions that apply to every repository of the
organisation ([custom organisation roles](https://docs.github.com/en/enterprise-cloud@latest/organizations/managing-peoples-access-to-your-organization-with-roles/permissions-of-custom-organization-roles)).
OpenFGA models the same thing as a `parent` relation the check walks up
([multi-tenant SaaS](https://openfga.dev/docs/use-cases/multi-tenant-saas)).

## The platform

- **Base** — given automatically on a user's first sign-in. What it opens — the platform's shop,
  news — is decided with the shop, see [_todo.md](../../_todo.md)
- **Administrator** — the first one is granted by a command in the binary after the owner's first
  sign-in ([deployment](../../deployment.md#one-time-setup)), later ones by an administrator. Holds every right on every level, so it sees and does
  everything inside every organisation and point

**The administrator is an ordinary role, not a flag.** It is a platform role that lists all rights,
so a narrower role — support, for instance — can later be cut out of it without a second mechanism.

**Crossing the tenant boundary is explicit and audited.** Every query is filtered by the
organisations the subject may see. When a right comes from a platform role, the filter is lifted for
that operation and the [audit log](audit.md) records the user, the right, the organisation, the point and the
action.

## Roles of the platform and of devices carry no pay

**A platform role is access only.** The platform is not an organisation: it has no points, no
payroll and no economics, so Base and Administrator make nobody an employee. If Crew ever pays
people of its own through the product, it registers itself as an organisation like any other
business. Decided 2026-12-03.

**A device role is access only**, for the same reason: a tablet is not paid.

## The organisation

**A new organisation holds one role: Owner.** Everything else — other organisation roles, roles for
points, roles for devices — is created by the organisation itself. Decided 2026-11-19.

**Owner is fixed.** It holds every `org.*` and `point.*` right, its rights cannot be edited, and an
organisation always has at least one employee holding it with a user linked. Without the rule, the last owner removes
their own rights and the organisation becomes unmanageable without touching the database.

**An owner needs no roles at points.** Their organisation role already reaches every point. The owner
is an employee like everybody else — see [employees](employees.md#the-owner-is-an-employee).

## Nobody grants more than they hold

Creating roles and assigning them are rights like any other. Without a limit, a manager who may
assign roles at a point assembles a role with every point right and gives it to themselves.

- **A role can be assembled only from rights its author holds** in that scope
- **A role can be given only if the giver holds every right in it** in that scope — for a point
  role, at every point it is given on — together with `staff.edit` there
- **Pay is a right of its own.** Giving a role at other than its default pay, and changing pay
  later, needs `payroll.edit` — decided 2026-12-03
- **Nobody gives a role to their own employee**, and nobody invites a user into an employee whose
  roles they could not have given — see [invitations](memberships.md#invitations)

Decided 2026-11-19. This replaces the earlier rule that a manager does not appoint managers: with
roles as data there is no "manager" to name, and the limit has to be on rights. Kubernetes RBAC uses
the same rule to prevent privilege escalation.

## Devices

A tablet at a point is a subject of its own, connected by a code — see
[authentication](authentication.md#a-point-device).

- **A point may have several devices with different rights** — a till and a stock tablet, for
  example
- **Device roles are a separate set** from the roles of employees, so an employee's role is never
  given to a device by mistake. Decided 2026-11-19
- **The `device` level is reserved in the first feature**: it exists in the schema, but no device
  role can be created — in the API or on the roles screen — until devices are in scope. Decided
  2026-12-13
- **Device roles are defined per organisation and hold only `point.*` rights.** A device is assigned
  one on its own point, and it never reaches beyond that point
- The same limit applies: nobody gives a device a role holding rights they do not hold themselves

## Rules carried over

- **A user exists above the tenant; an employee belongs to it.** The same human may work for two
  businesses as two employees linked to one user. Rights are always evaluated inside a single organisation — see
  [tenancy](../organisation/tenancy.md)
- **A discount entry may name the rights it needs** — later: with sales whoever sells applies any of them, see
  [discounts](../discounts/directory.md)
- **The timesheet is controlled by visibility, not by approval** — see
  [timesheet](../staff/timesheet.md)
