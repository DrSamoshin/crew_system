---
title: Rights and Roles
type: page
tags: [crew_system, operations, access, rights, roles, permissions]
sources: []
related: [_index.md, memberships.md, visibility.md, authentication.md, sessions.md, ../organisation/tenancy.md, ../discounts/directory.md, ../staff/absence.md, ../staff/events.md, ../_todo.md]
updated: 2026-12-02
stable: false
---

# Rights and Roles

Access is evaluated on three levels — the platform, an organisation and a point — with one
mechanism. A right says **what** it acts on; the level a role is bound to says **how far** it
reaches. Decided 2026-11-19.

## Three levels

| Level | What it is | Its roles |
|---|---|---|
| **Platform** | Crew itself: every organisation, the platform's own shop and news | Base, Administrator |
| **Organisation** | One business, the tenant boundary | Owner, plus roles the organisation creates |
| **Point** | One coffee shop or kitchen — the smallest unit of management | Roles the organisation creates |

**A point is the smallest unit access is granted on.** Roles for points are defined once per
organisation and assigned on a particular point, so ten coffee shops share one "Barista" role
rather than holding ten copies that drift apart at the first edit.

**Devices hold roles of their own.** A tablet at a counter is a subject separate from any person,
and its roles are a separate set — see [Devices](#devices).

## Rights

- **A right is a constant in the code**, never a table — see [memberships](memberships.md#a-right-is-a-constant-not-a-table)
- **Its prefix names what it acts on:** `point.`, `org.` or `platform.`
- **Rights are `view` and `edit` per feature.** A feature is an isolated area such as stock,
  employees or economics: `point.stock.view`, `point.stock.edit`, `org.employees.edit`
- **`edit` includes `view`.** This is the only dependency between rights
- **There are no special actions inside a feature.** Refunding, applying an inventory difference or
  confirming a receipt are covered by the feature's `edit`. Control comes from the audit log, which
  records who did what — not from splitting a feature into finer rights

The list of features is assembled block by block, as each block's rights are described. The staff
block names `org.absences` ([absence](../staff/absence.md)) and `org.events`
([events](../staff/events.md)) — both on the organisation, because a person's absence and an event
belong to no single point.

### Money is a feature like any other

What a person may see about money is the `view` right of the feature that holds it — selling shows
prices and revenue, economics shows cost and margin. There is no separate visibility mechanism —
see [visibility](visibility.md).

## Roles and scope

A role belongs to one level and may hold rights of its own level or below. Where it is bound decides
how far those rights reach:

| Role bound to | May hold | Reaches |
|---|---|---|
| A point P | `point.*` | P only |
| An organisation O | `org.*`, `point.*` | O and **every point of O**, including points created later |
| The platform | `platform.*`, `org.*`, `point.*` | Every organisation and every point |

So `point.stock.edit` in an organisation role means stock at every point of that organisation, and
the same right in a point role means stock at that point only.

**Rights add up and never subtract.** A person with a point role and an organisation role holds the
union. There are no denying rights: a point role cannot narrow what an organisation role grants.

## How it is checked in code

One function answers every access question: **does this subject hold right X on resource Y**.

```go
// each right knows what it acts on
var catalogue = map[string]Level{
    "point.stock.edit":     Point,
    "org.employees.edit":   Org,
    "platform.orgs.invite": Platform,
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
if !can(subject, "point.stock.edit", point) {
    return ErrNotFound
}
```

- **Roles are loaded once per request**, right after authentication, and the check runs in memory. A
  changed role is seen from the next request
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

- **Base** — given automatically on a person's first sign-in. What it opens — the platform's shop,
  news — is decided with the shop, see [_todo.md](../../_todo.md)
- **Administrator** — assigned by hand. Holds every right on every level, so it sees and does
  everything inside every organisation and point

**The administrator is an ordinary role, not a flag.** It is a platform role that lists all rights,
so a narrower role — support, for instance — can later be cut out of it without a second mechanism.

**Crossing the tenant boundary is explicit and audited.** Every query is filtered by the
organisations the subject may see. When a right comes from a platform role, the filter is lifted for
that operation and the audit log records the person, the right, the organisation, the point and the
action.

## The organisation

**A new organisation holds one role: Owner.** Everything else — other organisation roles, roles for
points, roles for devices — is created by the organisation itself. Decided 2026-11-19.

**Owner is fixed.** It holds every `org.*` and `point.*` right, cannot be edited, and an
organisation always has at least one person holding it. Without the rule, the last owner removes
their own rights and the organisation becomes unmanageable without touching the database.

**An owner needs no assignments at points.** Their organisation role already reaches every point.

## Nobody grants more than they hold

Creating roles and assigning them are rights like any other. Without a limit, a manager who may
assign roles at a point assembles a role with every point right and gives it to themselves.

- **A role can be assembled only from rights its author holds** in that scope
- **A role can be assigned only if the assigner holds every right in it** in that scope
- **Nobody assigns a role to themselves**

Decided 2026-11-19. This replaces the earlier rule that a manager does not appoint managers: with
roles as data there is no "manager" to name, and the limit has to be on rights. Kubernetes RBAC uses
the same rule to prevent privilege escalation.

## Devices

A tablet at a point is a subject of its own, connected by a code — see
[authentication](authentication.md#a-point-device).

- **A point may have several devices with different rights** — a till and a stock tablet, for
  example
- **Device roles are a separate set** from the roles of people, so a person's role is never given to
  a device by mistake. Decided 2026-11-19
- **Device roles are defined per organisation and hold only `point.*` rights.** A device is assigned
  one on its own point, and it never reaches beyond that point
- The same limit applies: nobody gives a device a role holding rights they do not hold themselves

## Rules carried over

- **A person exists above the tenant.** The same human may work for two businesses; an assignment is
  what attaches them to one. Rights are always evaluated inside a single organisation — see
  [tenancy](../organisation/tenancy.md)
- **A discount entry names the rights it needs** — see [discounts](../discounts/directory.md). How
  that fits rights that are only `view` and `edit` per feature is settled with the discounts block,
  see [_todo.md](../_todo.md)
- **The timesheet is controlled by visibility, not by approval** — see
  [timesheet](../staff/timesheet.md)
