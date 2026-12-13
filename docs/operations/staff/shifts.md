---
title: shifts, shift_assignments
type: reference
tags: [crew_system, operations, entity, staff, shifts, timesheet]
sources: []
related: [_index.md, timesheet.md, ../access/memberships.md, ../access/employees.md, pay.md, absence.md, absences.md, calendar.md, ../points/points.md, ../access/users.md, ../economics/profit.md, ../schema.md, events.md, ../../web/schedule.md]
updated: 2026-12-13
stable: false
---

# shifts, shift_assignments

The tables behind "one shift per point per day, each employee with their own time" — see
[timesheet](timesheet.md). Default times come from the point's opening hours — see
[points](../points/points.md#hours-are-reference-data-checked-by-some-operations). The week template
that held them before was a second weekly schedule of the same point and was removed 2026-12-03.

## `shifts`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | |
| `date` | `DATE NOT NULL` | The point's business day |
| `starts_at` | `TIMESTAMPTZ NOT NULL` | Earliest assignment start |
| `ends_at` | `TIMESTAMPTZ NOT NULL` | Latest assignment end |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (point_id, date)` — one shift per point per day, which also makes two managers assigning at
  once produce one row rather than two
- **Created with its first assignment and deleted with its last**, inside an open period. A closed
  month is not edited — see [month-close](../economics/month-close.md)
- **`starts_at` and `ends_at` are recalculated** in the same transaction as every change to the
  shift's assignments

## `shift_assignments`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `shift_id` | `UUID NOT NULL REFERENCES shifts(id)` | |
| `employee_role_id` | `UUID NOT NULL REFERENCES employee_roles(id)` | The employee and the role they work under, at its hourly rate |
| `planned_from` | `TIMESTAMPTZ NOT NULL` | |
| `planned_to` | `TIMESTAMPTZ NOT NULL` | |
| `actual_from` | `TIMESTAMPTZ` | Null means as planned |
| `actual_to` | `TIMESTAMPTZ` | Null means as planned |
| `created_by` | `UUID NOT NULL REFERENCES users(id)` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- **The plan is the fact unless corrected.** Null actual times read as the planned ones, and the
  manager fills them only for a deviation. An employee who did not come is a correction to zero length
- **Only a role with an hourly rate**: the referenced employee role has `hourly_rate`, checked on
  write
- **At a point of the role**: the shift's point is among the role's points, or the role is an
  organisation role, which reaches every point — see
  [employee_role_points](../access/memberships.md#employee_role_points)
- **Not on a day of absence**: the shift's date lies outside every absence of the employee in the
  organisation, checked on write — see [absence](absence.md#an-absence-blocks-shifts)
- **Not at a closed point**: the shift's date is before the point's `closes_on`, checked on write.
  Before `opens_on` shifts are allowed — preparing a new point is real labour of it, while shared
  costs still start only at opening. A shift's time is not limited by the opening hours either.
  Decided 2026-12-13 — see [points](../points/points.md#a-point-works-within-a-period)
- **The role must be valid on the shift's date** — see [employee_roles](../access/memberships.md#employee_roles)
- `CHECK (planned_to > planned_from)`, and the same for actual times when both are set
- **An employee may hold two rows in one shift** under different roles. Overlapping rows for the
  same employee in one shift are refused

## Labour cost of a point

Hours of every assignment at the point, times the hourly rate of its employee role, summed over
the month. Salaries and absences reach a point by other rules — see [pay](pay.md). Not stored: it is recalculated from these rows, which are frozen once the month closes — see
[pay](pay.md).
