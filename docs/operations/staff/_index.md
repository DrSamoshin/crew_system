---
title: Staff
type: topic-index
tags: [crew_system, operations, staff]
sources: []
related: [../_index.md, pay.md, timesheet.md, positions.md, shifts.md, absence.md, absences.md, events.md, calendar.md, ../access/visibility.md, ../economics/profit.md, ../schema.md]
updated: 2026-12-02
stable: false
---

# Staff

A person is in the system first because their work is a cost, and only second because they need
access. Labour is usually a coffee shop's second largest expense, and a point's profit cannot be
calculated without it.

## Logic

- [pay.md](pay.md) — a person's payroll in three parts, and which point each part is charged to
- [timesheet.md](timesheet.md) — one shift per point per day, the week template, plan as fact
- [absence.md](absence.md) — vacation and sick leave: blocked shifts, reduced salaries, balance,
  amount, distribution
- [calendar.md](calendar.md) — a person's salary days, shifts, absences and events in one view

## Tables

- [positions, person_positions, person_position_schedules, person_position_points](positions.md) —
  what a person works as, a salary and/or an hourly rate, the salary's days and points
- [shift_templates, shifts, shift_assignments](shifts.md) — default hours, the shift, each person's
  time in it
- [absences](absences.md) — a person away from work, with its amount
- [events, event_participants](events.md) — work-related events and who attends
