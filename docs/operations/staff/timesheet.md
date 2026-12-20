---
title: Shifts and Timesheet
type: page
tags: [crew_system, operations, staff, timesheet, schedule, shifts]
sources: []
related: [_index.md, shifts.md, pay.md, ../access/memberships.md, ../points/points.md, absence.md, calendar.md, ../economics/profit.md, ../economics/month-close.md, ../access/authentication.md, ../overview/concept.md, ../_todo.md, ../../first-feature.md, ../access/_index.md, ../../web/schedule.md]
updated: 2026-12-20
stable: false
---

# Shifts and Timesheet

A shift ties employees, a point and working time together. It exists so that labour can be costed at
the point where it was spent — see [pay](pay.md). Decided 2026-11-20, replacing the earlier
decision that a shift is not an entity.

## One shift per point per day

**A shift is a point's working day.** Inside it each employee has their own time:

```
Point A, 20 Nov — shift 08:00–22:00
  Anna   barista  08:00–15:00
  Boris  barista  12:00–22:00
  Vera   baker    06:00–11:00   -> the shift becomes 06:00–22:00
```

- **A shift exists only while somebody is assigned to it.** A day nobody is assigned to has no shift,
  so a closed day needs no status of its own
- **The shift's time is stored** and recalculated in the same transaction whenever an assignment is
  added, changed or removed: from the earliest start to the latest end. It is an exception to the
  rule that nothing derived is stored, taken so the schedule can be listed without aggregating — see
  [schema](../schema.md#conventions)
- **Time that runs past midnight belongs to the day it started**

## The point's hours give the defaults

A point has opening hours for each day of the week — Monday to Friday 08:00–22:00, Saturday and
Sunday 09:00–21:00 — see [points](../points/points.md#hours-are-reference-data-checked-by-some-operations).
**The hours create nothing.** When an employee is put on a day, the hours in force that day for that
weekday are filled in,
and the manager narrows or widens them. Decided 2026-12-03, replacing a separate week template that
was a second weekly schedule of the same point.

Changing the hours changes only the defaults offered from then on. Shifts already created keep the
times they were given.

The same hours decide which days the point worked when shared costs are distributed — see
[profit](../economics/profit.md#shared-costs-are-distributed-by-working-days).

## An assignment names a role

**An assignment is an employee, a role and a time.** The employee's role decides what it is worth —
see [employee_roles](../access/memberships.md#employee_roles).

- **Any role is put on a shift**, whatever its pay: hours times an hourly rate, a rate per shift, a
  share of a salary that is paid for the month anyway, or nothing — see [pay](pay.md). Decided
  2026-12-20
- **Only at a point of the role.** A point role is held at a list of points; an organisation role
  reaches every point
- **An employee with one such role gets it filled in**; with several, the role of their last
  assignment at this point is filled in, and with none such it is chosen. Each choice shows its form
  of pay. Decided 2026-12-20
- **"Last" is the assignment at this point with the latest planned start before the day being
  assigned, whose role is valid that day and reaches the point.** Without one nothing is filled in,
  so what is suggested is never refused. Decided 2026-12-20
- **Nobody is assigned on a day of their absence** — see [absence](absence.md#an-absence-blocks-shifts)
- **An employee may have two assignments in one shift** under different roles — a baker in the
  morning and a barista in the afternoon

## The plan is the fact unless corrected

**The planned time is the actual time by default.** The manager corrects only deviations. Decided
2026-11-20. Lateness, leaving early and not coming are recorded as a status and marks on the
assignment, not by playing with the times — see [shifts](shifts.md#shift_assignments).

A person does not record their own hours, so the figure their pay is calculated from is not their
own statement about themselves. Control over the manager is visibility rather than approval: the
owner sees the shifts and the resulting labour cost before the month closes. Staff recording their
own arrival and departure is not offered now; it needs a way to identify a person at a tablet, which
is open — see [_todo.md](../_todo.md).

Who arranges shifts is a right like any other — the `edit` right of the shifts feature at a point,
see [rights-and-roles](../access/rights-and-roles.md).

## Actions at a counter carry no shift

A sale, a refund or a write-off on a device records the device and the time, not a shift — see
[authentication](../access/authentication.md#who-was-at-the-counter). **Shifts are loosely coupled
to actions.** When the question is who was working when a refund was made, a report intersects the
action's time with the shift's assignments at that point. It is calculated when read, not stored.

## Cash reconciliation

Counting cash against recorded sales is still not described. A shift that opens and closes by itself
counts no money, so reconciliation, if it is needed, is an action of its own — see
[_todo.md](../_todo.md).
