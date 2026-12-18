---
title: Employees
type: page
tags: [crew_system, web, ui, staff, employees, roles]
sources: []
related: [_index.md, organisation.md, calendar.md, payroll.md, ../operations/access/employees.md, ../operations/access/memberships.md, ../operations/staff/pay.md, schedule.md, design.md, design/screens/organisation/_index.md]
updated: 2026-12-18
stable: false
---

# Employees

Screen 7 of the [web](_index.md): `/orgs/{org_id}/staff`, the Employees tab of the Employees section;
its Roles tab is described in [roles](organisation.md#roles). `staff.view` to see, `staff.edit` to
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

## Mock-ups

How they look — read with [design](design.md). Behaviour stays as described above.

- [employees change a role from a date desktop](design/screens/organisation/employees-change-a-role-from-a-date-desktop.png)
- [employees change a role from a date phone](design/screens/organisation/employees-change-a-role-from-a-date-phone.png)
- [employees dismiss desktop](design/screens/organisation/employees-dismiss-desktop.png)
- [employees dismiss phone](design/screens/organisation/employees-dismiss-phone.png)
- [employees dismiss refused desktop](design/screens/organisation/employees-dismiss-refused-desktop.png)
- [employees dismiss refused phone](design/screens/organisation/employees-dismiss-refused-phone.png)
- [employees employee card desktop](design/screens/organisation/employees-employee-card-desktop.png)
- [employees employee card phone](design/screens/organisation/employees-employee-card-phone.png)
- [employees give a role desktop](design/screens/organisation/employees-give-a-role-desktop.png)
- [employees give a role phone full height](design/screens/organisation/employees-give-a-role-phone-full-height.png)
- [employees linked account and unlink desktop](design/screens/organisation/employees-linked-account-and-unlink-desktop.png)
- [employees list desktop](design/screens/organisation/employees-list-desktop.png)
- [employees list phone](design/screens/organisation/employees-list-phone.png)
- [employees new employee desktop](design/screens/organisation/employees-new-employee-desktop.png)
- [employees new employee phone](design/screens/organisation/employees-new-employee-phone.png)
