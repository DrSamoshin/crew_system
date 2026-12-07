---
title: positions, person_positions, person_position_schedules, person_position_points
type: reference
tags: [crew_system, operations, entity, staff, payroll, positions, periods]
sources: []
related: [_index.md, pay.md, shifts.md, timesheet.md, absence.md, calendar.md, events.md, absences.md, ../access/people.md, ../access/rights-and-roles.md, ../points/points.md, ../organisation/organisations.md, ../economics/profit.md, ../schema.md]
updated: 2026-12-02
stable: false
---

# positions, person_positions, person_position_schedules, person_position_points

What a person works as, how they are paid for it, and which points it is charged to. A position is
separate from an access role: a role says what a person may do, a position says what they are paid —
see [pay](pay.md). Decided 2026-11-20; pay parts, schedules and points revised 2026-12-02.

**There is no separate employment record.** A person is employed by an organisation for as long as
they hold a valid position in it.

## `positions`

The organisation's list of positions, with default pay.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `name` | `VARCHAR(100) NOT NULL` | "Barista", "Manager". Unique on `(org_id, LOWER(name))` |
| `default_salary` | `NUMERIC(10,2)` | Per month |
| `default_hourly_rate` | `NUMERIC(10,2)` | Per hour |
| `active` | `BOOLEAN NOT NULL DEFAULT true` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- **A position belongs to an organisation**, like a role
- **Its values are defaults only**, copied into a person's position when it is given. Changing them
  changes nobody's pay
- **It names no point.** Two managers of two coffee shops hold one position and are charged to
  different points, so the point belongs to the person's position below

## `person_positions`

A person holding a position, with their own pay.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `person_id` | `UUID NOT NULL REFERENCES people(id)` | |
| `position_id` | `UUID NOT NULL REFERENCES positions(id)` | |
| `salary` | `NUMERIC(10,2)` | Per month. Null when the position has no salary |
| `hourly_rate` | `NUMERIC(10,2)` | Per hour. Null when the person is not assigned to shifts under it |
| `starts_on` | `DATE NOT NULL` | |
| `ends_on` | `DATE` | Null while it continues |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- **A salary, an hourly rate, or both.** `CHECK (salary IS NOT NULL OR hourly_rate IS NOT NULL)`. A
  manager may be paid a salary and also be assigned to shifts at an hourly rate under the same
  position
- **A person may hold several positions at once**, each with its own pay. Together they make the
  person's payroll — see [pay](pay.md)
- **A change is a new row.** A raise from the first of May closes the old row on the thirtieth of
  April and opens another. Editing pay in place would move months already reported. The same holds
  for the schedule and the points below: they hang off this row, so changing them opens a new row
  with its own
- **One row per person and position at a time**, enforced rather than trusted:

  ```sql
  EXCLUDE USING gist (
    person_id WITH =, position_id WITH =,
    daterange(starts_on, COALESCE(ends_on, 'infinity'), '[]') WITH &&
  )
  ```

- **Across organisations they may overlap.** A person lives above the tenant and can work for two
  businesses at once — see [people](../access/people.md)
- `CHECK (ends_on IS NULL OR ends_on >= starts_on)`, `CHECK (salary >= 0)`,
  `CHECK (hourly_rate >= 0)`
- **A row with a salary has at least one schedule day**, checked on write: without one, the salary
  has no days to be reduced against — see [absence](absence.md)

## `person_position_schedules`

The weekly schedule of a salary: which days of the week, at what hours.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `person_position_id` | `UUID NOT NULL REFERENCES person_positions(id)` | |
| `weekday` | `SMALLINT NOT NULL` | 1 Monday to 7 Sunday |
| `starts_at` | `TIME NOT NULL` | |
| `ends_at` | `TIME NOT NULL` | Earlier than `starts_at` means past midnight |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (person_position_id, weekday)`
- **Only for a salary.** The referenced row has a `salary`, checked on write. Hourly work is planned
  in [shifts](shifts.md), not here
- **The salary does not depend on how many days the month has.** The schedule decides the days shown
  in the [calendar](calendar.md) and the divisor when an absence reduces the salary — see
  [absence](absence.md)

## `person_position_points`

The points a salary is charged to.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `person_position_id` | `UUID NOT NULL REFERENCES person_positions(id)` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (person_position_id, point_id)`
- **The point belongs to the position's organisation**, checked on write
- **Only for a salary.** Shifts are charged to the point of the shift and need no row here
- **Several points share the salary equally.** None makes it a shared cost of the organisation — see
  [pay](pay.md)

## No payroll table

What a person is owed for a month is calculated when the month closes, from these rows, their
[shift assignments](shifts.md) and their [absences](absences.md), and is not stored. A figure derived
from rows that are themselves frozen needs no second copy, and a copy is what eventually disagrees.
