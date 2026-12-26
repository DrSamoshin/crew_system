---
title: Staff
type: topic-index
tags: [crew_system, operations, staff]
sources: []
related: [pay-taxes.md, ../_index.md, pay.md, timesheet.md, ../access/employees.md, ../access/memberships.md, shifts.md, absence.md, absences.md, events.md, calendar.md, ../access/visibility.md, ../economics/profit.md, ../schema.md, ../overview/scope.md]
updated: 2026-12-26
stable: false
---

# Staff

An employee is in the system first because their work is a cost, and only second because they need
access. Labour is usually a coffee shop's second largest expense, and a point's profit cannot be
calculated without it.

## Logic

- [pay.md](pay.md) — an employee's payroll in three parts, and which point each part is charged to
- [pay-taxes.md](pay-taxes.md) — the taxes on pay, from the organisation's own list of rates
- [timesheet.md](timesheet.md) — one shift per point per day, defaults from the point's hours, plan
  as fact
- [absence.md](absence.md) — vacation and sick leave: blocked shifts, reduced salaries, balance,
  amount, distribution
- [calendar.md](calendar.md) — an employee's shifts, absences and events in one view

Who an employee is, which roles they hold and at what pay is in access — see
[employees](../access/employees.md) and [employee_roles](../access/memberships.md#employee_roles). A
role is also a position.

## Tables

- [shifts, shift_assignments](shifts.md) — the shift, each employee's time in it
- [pay_tax_lists, pay_tax_rates](pay-taxes.md#tables) — the rates of taxes on pay, from which month
- [absences](absences.md) — an employee away from work, with its amount
- [events, event_participants](events.md) — work-related events and who attends
