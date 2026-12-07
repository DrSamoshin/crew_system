---
title: A Person's Calendar
type: page
tags: [crew_system, operations, staff, calendar, schedule]
sources: []
related: [_index.md, positions.md, shifts.md, timesheet.md, absence.md, absences.md, events.md, pay.md, ../access/visibility.md]
updated: 2026-12-02
stable: false
---

# A Person's Calendar

Everything that decides where a person is and what they are paid, day by day, in one view.
Decided 2026-12-02.

**The calendar is a view, not a table.** It reads rows that already exist and stores nothing of its
own.

## What a day shows

| Entry | Comes from | Shows |
|---|---|---|
| **Salary day** | The weekly schedule of each salary position valid that day — see [positions](positions.md) | Position and hours |
| **Shift** | Shift assignments at any point of the organisation — see [shifts](shifts.md) | Point, position, time, and the amount: hourly rate times hours |
| **Absence** | [absences](absences.md) | Kind, and the amount for a paid one |
| **Event** | [events](events.md) the person takes part in | Name, time, address |

- **An absence replaces salary days.** A day of absence shows the absence instead of the salary
  schedule, and no shift can be on it — see [absence](absence.md)
- **A salary day and a shift may share a day.** A salaried manager who also works shifts as an
  hourly barista has both
- **Events overlap anything.** They block nothing

## Whose calendar

A calendar is a person's within one organisation. A person working for two businesses has two, and
sees both; each business sees only its own.

## Where entries are made

The calendar is also where a manager adds an absence and an event for a person. Shifts are arranged
in the point's schedule, where the whole day of the point is visible — see
[timesheet](timesheet.md).

## Who sees it

A person always sees their own calendar, amounts included — see
[visibility](../access/visibility.md). Somebody else's needs the `view` right of the staff feature in
a scope the person belongs to, like their pay — see [pay](pay.md).
