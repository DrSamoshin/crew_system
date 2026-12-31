---
title: Employees
type: page
tags: [crew_system, web, ui, staff, employees, roles]
sources: []
related: [_index.md, organisation.md, calendar.md, payroll.md, ../operations/access/employees.md, ../operations/access/memberships.md, ../operations/staff/pay.md, schedule.md, design.md, design/screens/organisation/_index.md, design/screens/employees/_index.md]
updated: 2026-12-31
stable: false
---

# Employees

Screen 7 of the [web](_index.md): `/orgs/{org_id}/staff`, the Employees tab of the Employees section;
its Roles tab is described in [roles](organisation.md#roles). `staff.view` to see, `staff.edit` to
change; amounts need `payroll`. Decided 2026-12-13.

## The list

- **Name, roles with their points, account** — linked, invitation sent, or no account
- **Filters** by point and by role
- **Former employees** — who have held roles and have none valid today and none starting later — are
  hidden by default and seen alone with [Show only former](design.md#patterns). There the filters by point and by role look at the roles the person held, the choices of
  the role filter come from them too, and the column Roles shows them. Decided 2026-12-31. An employee who has never held a role is shown: they wait for their first role
  — see [employees](../operations/access/employees.md)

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
    it. Pay is filled in from the role's defaults: a salary, an hourly rate, a rate per shift or none.
    A salary has no weekdays or hours: its days are its shifts in the schedule (decided 2026-12-20)
  - **Change from a date** — pay or points: the current row ends the day before and a new one opens
  - **End a role** on a date
- **Dismiss** — every valid role ends on the chosen date, and a role given from a later day is
  deleted with it — see [employee_roles](../operations/access/memberships.md#employee_roles); once the
  date passes, the employee is a former one. History, shifts and pay stay
- **Delete** — in place of Dismiss, for an employee who has never held a role, with or without an
  account: one created by mistake, with nothing to dismiss. Confirmed; an invitation they were sent
  is deleted with them and stops working, and a linked account loses this organisation — see
  [employees](../operations/access/employees.md).
  Decided 2026-12-20
- **Links** to the employee's [calendar](calendar.md) and their [calculation](payroll.md#an-employees-calculation)

## Rights on this screen

- **Pay fields change only with `payroll.edit`.** Without it a role is given at its default pay
- **Amounts are shown only with `payroll.view`**
- **On one's own card** no role can be given and no invitation sent: nobody gives a role to their own
  employee — see [rights-and-roles](../operations/access/rights-and-roles.md#nobody-grants-more-than-they-hold)

## Mock-ups

How they look — read with [design](design.md). Behaviour stays as described above.

- [employees change a role from a date desktop](design/screens/employees/employees-change-a-role-from-a-date-desktop.png)
- [employees change a role from a date phone](design/screens/employees/employees-change-a-role-from-a-date-phone.png)
- [employees delete desktop](design/screens/employees/employees-delete-desktop.png)
- [employees delete phone](design/screens/employees/employees-delete-phone.png)
- [employees dismiss desktop](design/screens/employees/employees-dismiss-desktop.png)
- [employees dismiss phone](design/screens/employees/employees-dismiss-phone.png)
- [employees dismiss refused desktop](design/screens/employees/employees-dismiss-refused-desktop.png)
- [employees dismiss refused phone](design/screens/employees/employees-dismiss-refused-phone.png)
- [employees employee card desktop](design/screens/employees/employees-employee-card-desktop.png)
- [employees employee card phone](design/screens/employees/employees-employee-card-phone.png)
- [employees give a role desktop](design/screens/employees/employees-give-a-role-desktop.png)
- [employees give a role phone](design/screens/employees/employees-give-a-role-phone.png)
- [employees linked account and unlink desktop](design/screens/employees/employees-linked-account-and-unlink-desktop.png)
- [employees list desktop](design/screens/employees/employees-list-desktop.png)
- [employees list phone](design/screens/employees/employees-list-phone.png)
- [employees new employee desktop](design/screens/employees/employees-new-employee-desktop.png)
- [employees new employee phone](design/screens/employees/employees-new-employee-phone.png)
