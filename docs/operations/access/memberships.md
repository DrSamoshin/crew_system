---
title: roles, role_rights, assignments, invitations
type: reference
tags: [crew_system, operations, entity, access, roles, rights, payroll]
sources: []
related: [_index.md, rights-and-roles.md, visibility.md, users.md, employees.md, sessions.md, ../staff/pay.md, ../staff/shifts.md, ../staff/absence.md, ../staff/calendar.md, ../organisation/organisations.md, ../points/points.md, ../economics/costs-tables.md, ../schema.md, ../_todo.md, ../../first-feature.md, ../staff/timesheet.md, ../staff/absences.md, ../economics/profit.md, ../../deployment.md, ../../configuration.md, ../../_todo.md, ../discounts/discounts.md, ../staff/_index.md, audit.md, ../../web/organisation.md, ../../web/platform.md, ../../web/sign-in.md, ../../web/staff.md]
updated: 2026-12-17
stable: false
---

# roles, role_rights, assignments, invitations

The tables behind "a right says what it acts on, the level a role is bound to says how far it
reaches" — see [rights-and-roles](rights-and-roles.md).

**A role is also a position.** "Barista" is one row that says both what an employee may do and what
they are paid by default. Decided 2026-12-03, replacing separate positions of 2026-11-20.

## `roles`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `level` | `VARCHAR(16) NOT NULL` | `platform`, `org`, `point` or `device` |
| `org_id` | `UUID REFERENCES organisations(id)` | Null exactly when `level = 'platform'` |
| `name` | `VARCHAR(100) NOT NULL` | Unique on `(level, org_id, LOWER(name))` |
| `default_salary` | `NUMERIC(10,2)` | Per month |
| `default_hourly_rate` | `NUMERIC(10,2)` | Per hour |
| `is_owner` | `BOOLEAN NOT NULL DEFAULT false` | The fixed Owner role, one per organisation |
| `archived_at` | `TIMESTAMPTZ` | Set when a role with a history is retired |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- **Platform roles belong to the product**: Base and Administrator, seeded with the installation
- **Every other role belongs to an organisation.** A new organisation receives only Owner; roles for
  the organisation, for points and for devices are rows it creates
- **Pay only on `org` and `point` roles.** `CHECK (level IN ('org', 'point') OR (default_salary IS NULL AND default_hourly_rate IS NULL))`.
  The platform has no payroll and a device is not paid — see
  [rights-and-roles](rights-and-roles.md#roles-of-the-platform-and-of-devices-carry-no-pay)
- **A role may carry no pay at all** — an access-only role for an outside accountant, for instance
- **A role is paid one way: a salary or an hourly rate, never both.**
  `CHECK (default_salary IS NULL OR default_hourly_rate IS NULL)`. The same holds for an employee's
  role — see [employee_roles](#employee_roles). Decided 2026-12-17
- **Its pay values are defaults only**, copied into an employee's role when it is given. Changing
  them changes nobody's pay
- **`level = 'device'` is reserved in the first feature**: no device role is created until devices
  are in scope — see [rights-and-roles](rights-and-roles.md#devices)
- **`level = 'point'` and `level = 'device'` are both bound to points**, and are kept as separate
  levels so an employee's role is never given to a device
- **A role nobody has ever held is deleted; a role with a history is archived.** An archived role is
  not offered when roles are given, assignments already holding it run on to their end, and past
  assignments and payroll keep referring to it. Owner is never archived. Decided 2026-12-13 — see
  [web](../../web/organisation.md#roles)
- **Owner has `is_owner = true`**, holds every `org.*` and `point.*` right, and its rights are
  refused any edit. `UNIQUE (org_id) WHERE is_owner`
- **Saving a role validates its rights**: each exists in the catalogue and none sits above the role's
  level — a point or device role holds only `point.*`

## `role_rights`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `role_id` | `UUID NOT NULL REFERENCES roles(id) ON DELETE CASCADE` | |
| `right` | `VARCHAR(64) NOT NULL` | A constant, e.g. `point.shifts.edit` |

`UNIQUE (role_id, right)`.

### A right is a constant, not a table

There is no `rights` table. **The set of rights is defined by the code that checks them**, and a
table would be a copy of a source of truth living somewhere else — a row nothing checks grants
nothing, and a check with no row can still be written.

What a table would have bought is the list an interface needs to let an owner assemble a role. That
list is served from the code, with names and grouping the database would not have carried anyway.

The cost is accepted: no referential integrity on the string, so a right removed from the code
leaves rows behind. They are inert, and a migration clears them.

## Assignments

### `platform_assignments`

A platform role is given to a [user](users.md), because the platform is above every organisation and
has no employees.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `user_id` | `UUID NOT NULL REFERENCES users(id)` | |
| `role_id` | `UUID NOT NULL REFERENCES roles(id)` | A `platform` role |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (user_id, role_id)`
- **Base is written on a user's first sign-in.** The first Administrator is granted by a command in
  the binary, once, after the owner has signed in — see
  [deployment](../../deployment.md#one-time-setup); every later one is appointed by an administrator

### `employee_roles`

An [employee](employees.md) holding a role of their organisation, with their own pay, for a period.
Every organisation and point right, and every salary and hourly rate, comes from here.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `employee_id` | `UUID NOT NULL REFERENCES employees(id)` | |
| `role_id` | `UUID NOT NULL REFERENCES roles(id)` | An `org` or `point` role of the employee's organisation |
| `salary` | `NUMERIC(10,2)` | Per month. Null when this role is not salaried |
| `hourly_rate` | `NUMERIC(10,2)` | Per hour. Null when the employee is not put on shifts under it |
| `starts_on` | `DATE NOT NULL` | |
| `ends_on` | `DATE` | Null while it continues |
| `created_by` | `UUID REFERENCES users(id)` | Null for the founder's Owner role |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- **Pay starts as the role's defaults** and may be personal. **A salary or an hourly rate, never
  both**: `CHECK (salary IS NULL OR hourly_rate IS NULL)`. A manager on a salary who also works
  shifts holds a second role with an hourly rate — see [pay](../staff/pay.md). Decided 2026-12-17
- **Several roles at once**, including several at one point — a baker and a barista at different
  rates. Only the same role twice in overlapping periods is refused:

  ```sql
  EXCLUDE USING gist (
    employee_id WITH =, role_id WITH =,
    daterange(starts_on, COALESCE(ends_on, 'infinity'), '[]') WITH &&
  )
  ```

- **A change is a new row.** A raise from the first of May closes the old row on the thirtieth of
  April and opens another. The same holds for its points and its schedule below, which hang off this
  row. Editing in place would move months already reported
- **Rights end with the period.** A role whose `ends_on` was yesterday grants nothing today
- **Ending a role — or dismissing, which ends every role — is refused while something depends on it
  after the end date**: shift assignments of that employee and role, or absences after the last
  valid role. They are named, and the manager removes them or moves the date. Changing a row from a
  date checks that the new row still has an hourly rate and the point of every assignment after it;
  assignments refer to the employee and the role and take the rate of the row in force on their day —
  see [shifts](../staff/shifts.md#a-change-never-invalidates-what-is-scheduled). Decided 2026-12-13
- **Dismissing also deletes the rows that start after the chosen day**, with their points and
  schedule, in the same operation and audit record: a row that never started has no history, and the
  employee is a former one once the day passes. Assignments and absences after the day still refuse
  the dismissal, as above. Decided 2026-12-14
- `CHECK (ends_on IS NULL OR ends_on >= starts_on)`, `CHECK (salary >= 0)`, `CHECK (hourly_rate >= 0)`
- **A row with a salary has at least one schedule day**, checked on write: without one, an absence
  has no days to reduce the salary against — see [absence](../staff/absence.md)

### `employee_role_points`

The points a point role is held at. One list decides three things: where the role's rights reach,
where its salary is charged, and where the employee may be put on shifts under it.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `employee_role_id` | `UUID NOT NULL REFERENCES employee_roles(id)` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (employee_role_id, point_id)`
- **A point role has at least one point; an org role has none**, checked on write. An org role
  reaches every point of the organisation, including points created later
- **The point belongs to the employee's organisation**, checked on write
- **A salary is shared equally between the points.** An org role's salary is a shared cost of the
  organisation — see [pay](../staff/pay.md)

### `employee_role_schedules`

The weekly days and hours of a salary.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `employee_role_id` | `UUID NOT NULL REFERENCES employee_roles(id)` | |
| `weekday` | `SMALLINT NOT NULL` | 1 Monday to 7 Sunday |
| `starts_at` | `TIME NOT NULL` | |
| `ends_at` | `TIME NOT NULL` | Earlier than `starts_at` means past midnight |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (employee_role_id, weekday)`
- **Only for a salary.** The referenced row has a `salary`, checked on write. Hourly work is planned
  in [shifts](../staff/shifts.md), not here, and no shift of the employee may fall within these hours
- **The salary does not depend on how many days the month has.** The schedule decides the days shown
  in the [calendar](../staff/calendar.md) and the divisor when an absence reduces the salary

### Writing an assignment checks the assigner

- **`staff.edit` in the scope**: the organisation for an org role, every listed point for a point
  role
- **Every right of the role** held by the assigner in that scope
- **`payroll.edit` for money**: pay different from the role's defaults, and any later change of pay,
  needs it. `staff.edit` alone gives a role only at its default pay
- **Not their own employee** — nobody gives themselves a role

See [rights-and-roles](rights-and-roles.md#nobody-grants-more-than-they-hold). A device's role is a
column on the device itself — see [devices](sessions.md#devices).

### No payroll table

What an employee is owed for a month is calculated from these rows, their
[shift assignments](../staff/shifts.md) and their [absences](../staff/absences.md), and is not
stored. A figure derived from other rows needs no second copy, and a copy is what eventually
disagrees.

## `invitations`

**An invitation is written for an employee** and links a user to them. The employee already exists
with their roles; the invitation grants no role of its own. Decided 2026-12-03.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `employee_id` | `UUID NOT NULL REFERENCES employees(id)` | |
| `code` | `VARCHAR(32) NOT NULL UNIQUE` | Also what the link carries |
| `expires_at` | `TIMESTAMPTZ NOT NULL` | 7 days by default — accepted by a person, not a device; see [configuration](../../configuration.md#what-is-configured-so-far) |
| `used_at` | `TIMESTAMPTZ` | |
| `revoked_at` | `TIMESTAMPTZ` | Set when it is revoked before use; the row stays |
| `created_by` | `UUID NOT NULL REFERENCES users(id)` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

- **Accepting it signs the person in and sets the employee's `user_id`** — see
  [employees](employees.md#linking-and-unlinking-a-user)
- **The creator is checked when it is created**: `staff.edit` in a scope of the employee, and every
  right of every valid role the employee holds. Otherwise a manager invites themselves into a richer
  employee
- **Single use**, and revocable before it is used: revoking sets `revoked_at` and keeps the row, so a
  list shows it as revoked and opening its link says it was revoked — ask for a new one. Decided
  2026-12-13
- **It is a bearer credential.** Whoever holds the link becomes the employee's user, because there is
  nobody to bind it to: the invited person may have no account yet, and binding it to an email would
  rest on a value that is deliberately not identity. Short life and single use are what limit the
  damage, and a wrong link is undone by unlinking

## `registration_invitations`

An organisation is registered only by invitation from the platform. Decided 2026-11-19.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `code` | `VARCHAR(32) NOT NULL UNIQUE` | Also what the link carries |
| `expires_at` | `TIMESTAMPTZ NOT NULL` | 14 days by default — see [configuration](../../configuration.md#what-is-configured-so-far) |
| `used_at` | `TIMESTAMPTZ` | |
| `revoked_at` | `TIMESTAMPTZ` | Set when it is revoked before use; the row stays |
| `org_id` | `UUID REFERENCES organisations(id)` | The organisation it created, once used |
| `created_by` | `UUID NOT NULL REFERENCES users(id)` | A user holding `platform.orgs.edit` |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

- **Accepting it signs the person in and, in one transaction, creates the organisation, its Owner
  role, an employee linked to the user and that employee's Owner role** — see
  [employees](employees.md#the-owner-is-an-employee)
- Single use, revocable through `revoked_at` the same way, and a bearer credential, for the same
  reasons as an invitation for an employee
- A new owner is not guided through first steps: they land in the Points section — see [sign-in](../../web/sign-in.md#sign-in)
