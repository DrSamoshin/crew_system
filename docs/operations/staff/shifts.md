---
title: shifts, shift_assignments, shift_patterns
type: reference
tags: [crew_system, operations, entity, staff, shifts, timesheet]
sources: []
related: [_index.md, timesheet.md, ../access/memberships.md, ../access/employees.md, pay.md, absence.md, absences.md, calendar.md, ../points/points.md, ../access/users.md, ../economics/profit.md, ../schema.md, events.md, ../../web/schedule.md]
updated: 2026-12-13
stable: false
---

# shifts, shift_assignments, shift_patterns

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
| `employee_id` | `UUID NOT NULL REFERENCES employees(id)` | |
| `role_id` | `UUID NOT NULL REFERENCES roles(id)` | The role worked under; its rate is the one in force on the shift's date |
| `planned_from` | `TIMESTAMPTZ NOT NULL` | |
| `planned_to` | `TIMESTAMPTZ NOT NULL` | |
| `actual_from` | `TIMESTAMPTZ` | Null means as planned |
| `actual_to` | `TIMESTAMPTZ` | Null means as planned |
| `status` | `VARCHAR(10) NOT NULL DEFAULT 'scheduled'` | `scheduled`, or `missed` — the employee did not come |
| `late` | `BOOLEAN NOT NULL DEFAULT false` | Came late through their own fault |
| `left_early` | `BOOLEAN NOT NULL DEFAULT false` | Left early through their own fault |
| `pattern_id` | `UUID REFERENCES shift_patterns(id)` | The recurring shift it was made from; null for a one-off |
| `detached` | `BOOLEAN NOT NULL DEFAULT false` | Changed on its own; a change of its pattern leaves it alone |
| `created_by` | `UUID REFERENCES users(id)` | Null when made from a pattern by the system |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- **The plan is the fact unless corrected.** Null actual times read as the planned ones, and the
  manager fills them only for a deviation. Hours always come from the times
- **Attendance is a status and marks, not a trick with the times.** Decided 2026-12-13:
  - **`missed`** — the employee did not come: no actual times, no marks, zero hours; the plan stays,
    so the record shows who was expected. `CHECK (status <> 'missed' OR (actual_from IS NULL AND actual_to IS NULL AND NOT late AND NOT left_early))`
  - **`late`** needs an actual start after the planned one, **`left_early`** an actual end before the
    planned one, checked on write. Both may be set on one assignment
  - **Corrected times with no mark** are a change by agreement — the manager asked to start later or
    let the employee go earlier; no fault is recorded
  - **Marked only on the day of the shift or later**
  - **Cancelling a shift in advance deletes the assignment**; the audit log keeps what it was
- **The employee and the role, not a period of it.** Decided 2026-12-13. The rate, the points and the
  validity come from the `employee_roles` row of that employee and role in force on the shift's date.
  A raise from a date needs no change to shifts: those after it are paid at the new rate. Ending a
  role or dismissing an employee is refused while assignments of that role lie after the end date —
  see [employee_roles](../access/memberships.md#employee_roles)
- **Only a role with an hourly rate**: the row in force that day has `hourly_rate`, checked on write
- **At a point of the role**: the shift's point is among the role's points, or the role is an
  organisation role, which reaches every point — see
  [employee_role_points](../access/memberships.md#employee_role_points)
- **Not on a day of absence**, unless `missed`: a `scheduled` assignment's date lies outside every
  absence of the employee, checked on write; a `missed` one may lie inside it — see [absence](absence.md#an-absence-blocks-shifts)
- **Not at a closed point**: the shift's date is before the point's `closes_on`, checked on write.
  Before `opens_on` shifts are allowed — preparing a new point is real labour of it, while shared
  costs still start only at opening. A shift's time is not limited by the opening hours either.
  Decided 2026-12-13 — see [points](../points/points.md#a-point-works-within-a-period)
- **The role must be valid on the shift's date**: a row of that employee and role covers it, checked
  on write
- `CHECK (planned_to > planned_from)`, and the same for actual times when both are set
- **Nobody is in two places at once.** Decided 2026-12-13:
  - **No two assignments of one employee overlap**, at any point of the organisation, around midnight
    included, compared on planned times and with `missed` ones counted — the plan is what the manager
    arranges. Enforced by the database:
    `EXCLUDE USING gist (employee_id WITH =, tstzrange(planned_from, planned_to) WITH &&)`.
    Two rows in one shift under different roles — a baker in the morning, a barista in the
    afternoon — are fine as long as their times do not meet
  - **No assignment overlaps the hours of the employee's salary schedule** on that day, checked on
    write: a manager on a salary 09:00–13:00 may work a shift as a barista 14:00–20:00 the same day,
    not 12:00–20:00

## A change never invalidates what is scheduled

**Anything an assignment or an absence is checked against is checked again when it changes.** If the
change would make an existing assignment or absence invalid — in the future or in the past — it is
refused, and the ones in the way are named. The manager removes or moves them and repeats the change.
Nothing is corrected silently. Decided 2026-12-13.

| Change | Checked against what is scheduled |
|---|---|
| Ending a role, dismissing | Assignments of that role, and absences, after the end date — see [employee_roles](../access/memberships.md#employee_roles) |
| A role changed from a date | Assignments after the date: the new row has an hourly rate and holds each one's point, and its salary hours overlap none of them |
| An absence created or moved | `scheduled` assignments of the employee on its days; `missed` ones do not block it — see [absence](absence.md#an-absence-blocks-shifts) |
| A point's closing date | Assignments on or after it — see [points](../points/points.md#a-point-works-within-a-period) |
| A point's opening date or hours | Nothing: shifts before opening and outside the hours are allowed |
| A role's rights or default pay | Nothing: an employee's pay is their own |
| Archiving a role | Nothing: assignments already holding it run on |

**A recurring shift makes assignments by the same rules**: a day that would be refused is skipped and
listed with its reason, and nothing existing changes — see [shift_patterns](#shift_patterns).

## `shift_patterns`

**A recurring shift of an employee**: the same role at the same point on the same weekdays at the same
hours — "Anna works Tuesdays and Thursdays, 10:00–18:00". Recurrence belongs to a person, not to a
week, which is how a coffee shop is arranged. Decided 2026-12-13, replacing copying a week.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `employee_id` | `UUID NOT NULL REFERENCES employees(id)` | |
| `role_id` | `UUID NOT NULL REFERENCES roles(id)` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | |
| `weekdays` | `SMALLINT[] NOT NULL` | 1 Monday to 7 Sunday |
| `starts_at` | `TIME NOT NULL` | |
| `ends_at` | `TIME NOT NULL` | Earlier than `starts_at` means past midnight |
| `starts_on` | `DATE NOT NULL` | |
| `ends_on` | `DATE` | Null while it continues |
| `created_by` | `UUID NOT NULL REFERENCES users(id)` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- **It makes ordinary assignments ahead** — for the next **28 days** by default, a configured
  horizon — and a daily job moves the window on. Every assignment it makes is an ordinary one, with
  `pattern_id` set: all the rules apply, it has a status and marks, and payroll, the schedule and the
  calendar treat it like any other. Made by the system, so recorded in the audit log as a system
  action
- **Real assignments, not virtual ones**: every check — absences, overlaps, salary hours, a closed
  point — and the rule that a change never invalidates what is scheduled work on rows that exist. An
  absence far ahead sees the recurring shifts it collides with
- **A day that would be refused is skipped** — a vacation, a closed point — and listed with its
  reason on the pattern; the next run does not try it again unless the obstacle is gone
- **One occurrence changed or deleted on its own** becomes `detached` (or is gone); the rest of the
  series is untouched
- **Changing a pattern from a date** replaces its future occurrences that are still `scheduled`, not
  detached and without marks; past and detached ones stay. **Ending it** sets `ends_on` and removes the
  same future occurrences after it
- **A one-off shift is arranged as before**, with no pattern

## Labour cost of a point

Hours of every assignment at the point, times the hourly rate of the employee's role row in force on
the shift's date, summed over
the month. Salaries and absences reach a point by other rules — see [pay](pay.md). Not stored: it is recalculated from these rows, which are frozen once the month closes — see
[pay](pay.md).
