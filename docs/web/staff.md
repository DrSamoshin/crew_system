---
title: Employees
type: page
tags: [crew_system, web, ui, staff, employees, roles]
sources: []
related: [_index.md, organisation.md, calendar.md, payroll.md, ../operations/access/employees.md, ../operations/access/memberships.md, ../operations/staff/pay.md, schedule.md]
updated: 2026-12-15
stable: false
---

# Employees

Screen 7 of the [web](_index.md): `/orgs/{org_id}/staff`. `staff.view` to see, `staff.edit` to
change; amounts need `payroll`. Decided 2026-12-13.

## The list

- **Name, roles with their points, account** — linked, invitation sent, or no account
- **Filters** by point and by role
- **Former employees** — with no valid role left — are hidden by default

## Creating an employee

Only a name. Roles are given on the card — see [employees](../operations/access/employees.md).

## An employee's card

- **Name** changes freely
- **Account**:
  - **No account** — Invite creates a link and a code to copy (no QR code, decided 2026-12-15), with the date
    it expires; a sent invitation can be revoked
  - **Linked** — the user's name and email, and Unlink, confirmed
- **Roles** — current, future and past, with their history — see
  [employee_roles](../operations/access/memberships.md#employee_roles):
  - **Give a role**: the role, its points for a point role, a start date — today by default, and **it
    may lie in the past**: a forgotten employee is entered after the fact, and the audit log records
    it. Pay is filled in from the role's defaults. A salaried role needs its weekdays and hours
  - **Change from a date** — pay, schedule or points: the current row ends the day before and a new
    one opens
  - **End a role** on a date
- **Dismiss** — every valid role ends on the chosen date, and a role given from a later day is
  deleted with it — see [employee_roles](../operations/access/memberships.md#employee_roles); once the
  date passes, the employee is a former one. History, shifts and pay stay
- **Links** to the employee's [calendar](calendar.md) and their [calculation](payroll.md#an-employees-calculation)

## Rights on this screen

- **Pay fields change only with `payroll.edit`.** Without it a role is given at its default pay
- **Amounts are shown only with `payroll.view`**
- **On one's own card** no role can be given and no invitation sent: nobody gives a role to their own
  employee — see [rights-and-roles](../operations/access/rights-and-roles.md#nobody-grants-more-than-they-hold)
