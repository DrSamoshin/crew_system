---
title: shift_templates, shifts, shift_assignments
type: reference
tags: [crew_system, operations, entity, staff, shifts, timesheet]
sources: []
related: [_index.md, timesheet.md, positions.md, pay.md, absence.md, absences.md, calendar.md, ../points/points.md, ../access/people.md, ../economics/profit.md, ../schema.md, events.md]
updated: 2026-12-02
stable: false
---

# shift_templates, shifts, shift_assignments

The tables behind "one shift per point per day, each person with their own time" — see
[timesheet](timesheet.md).

## `shift_templates`

Default working hours of a point for each day of the week.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | |
| `weekday` | `SMALLINT NOT NULL` | 1 Monday to 7 Sunday |
| `starts_at` | `TIME NOT NULL` | |
| `ends_at` | `TIME NOT NULL` | Earlier than `starts_at` means past midnight |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (point_id, weekday)`. A weekday with no row offers no default
- **It creates nothing.** Its only use is the time filled in when a person is assigned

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
| `person_position_id` | `UUID NOT NULL REFERENCES person_positions(id)` | The person and the position they work under, at its hourly rate |
| `planned_from` | `TIMESTAMPTZ NOT NULL` | |
| `planned_to` | `TIMESTAMPTZ NOT NULL` | |
| `actual_from` | `TIMESTAMPTZ` | Null means as planned |
| `actual_to` | `TIMESTAMPTZ` | Null means as planned |
| `created_by` | `UUID NOT NULL REFERENCES people(id)` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- **The plan is the fact unless corrected.** Null actual times read as the planned ones, and the
  manager fills them only for a deviation. A person who did not come is a correction to zero length
- **Only a position with an hourly rate**: the referenced person position has `hourly_rate`, checked
  on write
- **Not on a day of absence**: the shift's date lies outside every absence of the person in the
  organisation, checked on write — see [absence](absence.md#an-absence-blocks-shifts)
- **The position must be valid on the shift's date** — see [positions](positions.md)
- `CHECK (planned_to > planned_from)`, and the same for actual times when both are set
- **A person may hold two rows in one shift** under different positions. Overlapping rows for the
  same person in one shift are refused

## Labour cost of a point

Hours of every assignment at the point, times the hourly rate of its person position, summed over
the month. Salaries and absences reach a point by other rules — see [pay](pay.md). Not stored: it is recalculated from these rows, which are frozen once the month closes — see
[pay](pay.md).
