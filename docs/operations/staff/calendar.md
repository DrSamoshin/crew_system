---
title: An Employee's Calendar
type: page
tags: [crew_system, operations, staff, calendar, schedule]
sources: []
related: [_index.md, ../access/memberships.md, shifts.md, timesheet.md, absence.md, absences.md, events.md, pay.md, ../access/visibility.md, ../../first-feature.md, ../access/employees.md, ../_todo.md, ../../web/calendar.md]
updated: 2026-12-13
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
| **Salary day** | The weekly schedule of each salaried role valid that day — see [employee_roles](../access/memberships.md#employee_roles) | Role and hours |
| **Shift** | Shift assignments at any point of the organisation — see [shifts](shifts.md) | Point, role, time, and the amount: hourly rate times hours |
| **Absence** | [absences](absences.md) | Kind, and the amount for a paid one |
| **Event** | [events](events.md) the employee takes part in | Name, time, address |

- **An absence replaces salary days.** A day of absence shows the absence instead of the salary
  schedule. A shift on it can only be `missed`, and is shown beside the absence, marked as not come,
  with zero amount — the calendar matches the schedule — see [absence](absence.md#an-absence-blocks-shifts)
- **A salary day and a shift may share a day, not the same hours.** A salaried manager who also
  works shifts as an hourly barista has both, one after the other — see
  [shifts](shifts.md#shift_assignments)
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
