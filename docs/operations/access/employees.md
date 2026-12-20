---
title: employees
type: reference
tags: [crew_system, operations, entity, access, staff, employees]
sources: []
related: [_index.md, users.md, memberships.md, rights-and-roles.md, ../staff/pay.md, ../staff/shifts.md, ../staff/absences.md, ../staff/events.md, ../staff/calendar.md, ../organisation/tenancy.md, ../schema.md, ../../first-feature.md, visibility.md, ../_todo.md, authentication.md, sessions.md, ../staff/_index.md, ../overview/concept.md, audit.md, ../../web/sign-in.md, ../../web/staff.md]
updated: 2026-12-20
stable: false
---

# employees

Somebody who works for one organisation. An employee holds the roles, the pay, the shifts and the
absences; a [user](users.md) is only how they sign in. Decided 2026-12-03.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `user_id` | `UUID REFERENCES users(id)` | Null until somebody accepts an invitation |
| `display_name` | `VARCHAR(100) NOT NULL` | As the business knows them |
| `created_by` | `UUID REFERENCES users(id)` | Null for the founder of the organisation |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

## Rules

- **An employee is data of the organisation.** It is created by a user holding `staff.edit` in a
  scope of that organisation, and tenant isolation applies to it like any other row — see
  [tenancy](../organisation/tenancy.md)
- `UNIQUE (org_id, user_id)` — one user is at most one employee of a business. Null `user_id` is
  not unique, so any number of employees may have no user
- **An employee without a user is an ordinary state.** Roles, pay, shifts, absences and events work
  the same; the employee simply cannot sign in
- **An employee is deleted only while they have never held a role** — one created by mistake, with
  no history to keep. Shifts, absences and events need a valid role, so such an employee has none of
  them. **Invitations and the account do not count**: the employee's invitations, in any state, are
  deleted with them, and one still open stops working; a linked user stays a user and loses only
  this organisation, where without a role they held no rights. An employee who has ever held a
  role stays and is dismissed instead: a role carries pay, points and dates, even one given by
  mistake and ended at once. Deleting needs `staff.edit` reaching the employee, as creating does,
  and is recorded in the [audit](audit.md) log; the records of the creation and of the invitations
  stay. Decided 2026-12-20
- **Employed for as long as they hold a valid role.** There is no separate employment record; the
  periods of their [roles](memberships.md#employee_roles) say when they worked. **There is no active flag**:
  a former employee is one who has held roles and has none valid today and none starting later, and
  dismissal ends the roles — one source of truth. An employee who has never held a role is not a
  former one: they are new and wait for their first role; one whose role starts later is not either
  (decided 2026-12-20). A former employee with a linked user still sees their own history in Mine, with no rights;
  unlinking the user ends that. Decided 2026-12-13
- **A point scope reaches an employee through any of their roles at that point, ended ones
  included**: a point's former people stay with the point, for its history and to be taken on again.
  `org.staff.*` reaches every employee. Decided 2026-12-14
- **An employee with no role at all is reached by every `point.staff.*` holder of the
  organisation**, so a point manager who creates one can go on and give the first role. Once the
  employee holds a role, only the scopes of their roles reach them. Decided 2026-12-14

## Linking and unlinking a user

**A user is linked by an invitation written for this employee** — see
[invitations](memberships.md#invitations). Accepting it signs the person in and sets `user_id`.

- An invitation for an employee who already has a user is refused
- Accepting is refused if the user is already another employee of the same organisation
- **Unlinking** sets `user_id` back to null — a wrong person was linked, or somebody lost access to
  their account. The employee, their pay and their history stay. Recorded in the [audit log](audit.md),
  which is the whole history of links

Nothing is merged and nothing is moved between rows: the employee was the same row from the start.

## The owner is an employee

An organisation is created by a registration invitation, and in the same transaction the person
accepting it becomes an employee of the new organisation, linked to their user, holding the fixed
Owner role — see [registration_invitations](memberships.md#registration_invitations). Owner carries no
pay unless somebody with `payroll.edit` gives it one.

## Rights are evaluated through the employee

A signed-in user acting in an organisation acts as their employee there. Their organisation and point
rights are the rights of that employee's valid roles; their platform rights come from the user — see
[rights-and-roles](rights-and-roles.md#how-it-is-checked-in-code).
