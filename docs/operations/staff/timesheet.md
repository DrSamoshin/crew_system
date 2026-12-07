---
title: Shifts and Timesheet
type: page
tags: [crew_system, operations, staff, timesheet, schedule, shifts]
sources: []
related: [_index.md, shifts.md, pay.md, positions.md, absence.md, calendar.md, ../economics/profit.md, ../economics/month-close.md, ../access/authentication.md, ../overview/concept.md, ../_todo.md]
updated: 2026-12-02
stable: false
---

# Shifts and Timesheet

A shift ties people, a point and working time together. It exists so that labour can be costed at
the point where it was spent — see [pay](pay.md). Decided 2026-11-20, replacing the earlier
decision that a shift is not an entity.

## One shift per point per day

**A shift is a point's working day.** Inside it each person has their own time:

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

## A week template gives the defaults

A point has a template of default working hours for each day of the week — Monday to Friday
08:00–22:00, Saturday and Sunday 09:00–21:00. **The template creates nothing.** When a person is
assigned to a day, the template's time for that weekday is filled in, and the manager narrows it.

Changing the template changes only the defaults offered from then on. Shifts already created keep
the times they were given.

## An assignment names a position

**An assignment is a person, a position and a time.** The person's position decides the hourly
rate — see [positions](positions.md).

- **Only a position with an hourly rate is assigned to a shift.** A salary does not depend on hours
  and is not costed from shifts; its days come from its own weekly schedule
- **A person with one such position gets it filled in**; choosing is needed only when they hold
  several
- **Nobody is assigned on a day of their absence** — see [absence](absence.md#an-absence-blocks-shifts)
- **A person may have two assignments in one shift** under different positions — a baker in the
  morning and a barista in the afternoon

## The plan is the fact unless corrected

**The planned time is the actual time by default.** The manager corrects only deviations — late,
left early, did not come. Decided 2026-11-20.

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
