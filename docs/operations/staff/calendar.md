---
title: An Employee's Calendar
type: page
tags: [crew_system, operations, staff, calendar, schedule]
sources: []
related: [_index.md, ../access/memberships.md, shifts.md, timesheet.md, absence.md, absences.md, events.md, pay.md, ../access/visibility.md, ../../first-feature.md, ../access/employees.md, ../_todo.md, ../../web/calendar.md]
updated: 2026-12-20
stable: false
---

# An Employee's Calendar

Everything that decides where an employee is and what they are paid, day by day, in one view.
Decided 2026-12-02.

**The calendar is a view, not a table.** It reads rows that already exist and stores nothing of its
own.

## What a day shows

| Entry | Comes from | Shows |
|---|---|---|
| **Shift** | Shift assignments at any point of the organisation, under any role — see [shifts](shifts.md) | Point, role, time, and what it is worth: hourly rate times hours, the rate per shift, "in the salary" or "no pay" |
| **Absence** | [absences](absences.md) | Kind, and the amount for a paid one |
| **Event** | [events](events.md) the employee takes part in | Name, time, address |

- **A day of absence shows the absence.** A shift on it can only be `missed`, and is shown beside the
  absence, marked as not come, with zero amount — the calendar matches the schedule — see
  [absence](absence.md#an-absence-blocks-shifts)
- **Two shifts may share a day, not the same hours.** A manager on a salary who also works as a
  barista has two shifts under two roles, one after the other — see [shifts](shifts.md#shift_assignments).
  Salary days of a weekly schedule are gone since 2026-12-20: a salary works shifts
- **Events overlap anything.** They block nothing

## Whose calendar

A calendar belongs to an employee, and so to one organisation. A person working for two businesses is
two employees with two calendars; their user sees both, and each business sees only its own.

## Where entries are made

The calendar is also where a manager adds an absence and an event for an employee. Shifts are arranged
in the point's schedule, where the whole day of the point is visible — see
[timesheet](timesheet.md).

## Who sees it

An employee always sees their own calendar, amounts included — see
[visibility](../access/visibility.md). Somebody else's needs `staff.view` in a scope the employee's roles
reach; the amounts in it need `payroll.view` there — see
[rights-and-roles](../access/rights-and-roles.md#features-of-the-first-release).
