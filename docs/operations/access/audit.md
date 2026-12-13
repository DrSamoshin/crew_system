---
title: audit_records
type: reference
tags: [crew_system, operations, entity, access, audit]
sources: []
related: [_index.md, rights-and-roles.md, employees.md, users.md, memberships.md, sessions.md, ../schema.md, ../../first-feature.md, ../../architecture.md, ../../deployment.md, ../_todo.md, authentication.md, ../../web/platform.md]
updated: 2026-12-13
stable: false
---

# audit_records

Every change made in the system, who made it and what it was before. Decided 2026-12-13.

**The audit log is the control the design relies on.** Rights are only `view` and `edit` per feature
with no special actions inside them, so who refunded, who moved a shift or who changed a rate is
answered here rather than prevented by finer rights — see
[rights-and-roles](rights-and-roles.md#rights). Without a month close it is also the only record of a
correction to an old month — see [first feature](../../first-feature.md#without-a-month-close).

## What is recorded

**Every write operation.** One mechanism in the service layer writes a record for every request that
changes something; reads are not recorded, except an administrator's reading of the log itself.

- **The action is the `operationId`** of the operation in `api/openapi.yaml` — see
  [architecture](../../architecture.md#api). A new operation is recorded with no extra work, and
  nobody can forget to add it to a list
- **Written in the same transaction as the change.** There is no change without its record, and a
  change rolled back takes its record with it. A log written separately leaves a gap whenever
  something fails between the two
- **Commands outside the API are recorded too**: the command that grants the first administrator is
  a system action — see [deployment](../../deployment.md#one-time-setup)

## `audit_records`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `occurred_at` | `TIMESTAMPTZ NOT NULL` | |
| `actor_kind` | `VARCHAR(10) NOT NULL` | `user`, `device` or `system` |
| `user_id` | `UUID REFERENCES users(id)` | Set when a user acted |
| `device_id` | `UUID REFERENCES devices(id)` | Set when a device acted |
| `employee_id` | `UUID REFERENCES employees(id)` | The employee the user acted as, when acting in an organisation |
| `org_id` | `UUID REFERENCES organisations(id)` | The organisation acted in; null for platform actions |
| `point_id` | `UUID REFERENCES points(id)` | The point acted at, when there is one |
| `via_platform_role` | `BOOLEAN NOT NULL DEFAULT false` | The right came from a platform role — an administrator acting inside an organisation |
| `action` | `VARCHAR(100) NOT NULL` | The `operationId`, or the name of a system command |
| `target_type` | `VARCHAR(50)` | The table of the row changed |
| `target_id` | `UUID` | The row changed |
| `payload` | `JSONB NOT NULL` | See below |
| `request_id` | `VARCHAR(64)` | Ties the record to the request's logs |

- **Append-only, enforced by the database.** A trigger created by a migration refuses `UPDATE`,
  `DELETE` and `TRUNCATE` on this table, whoever sends them. Privileges could not do it: the
  application applies its own migrations, so its database role owns the table, and an owner holds
  every privilege. The trigger could only be dropped by a migration, and a migration is a task the
  owner approves. Decided 2026-12-13
- **No `updated_at`.** A record is never changed, which is the one exception to the convention of
  the schema — see [schema](../schema.md#conventions)
- **References are kept, not cascaded.** Users, employees, devices, organisations and points are
  deactivated rather than deleted, so a record always points at something

### The payload

One JSONB field, so the log's schema does not change with every operation:

```json
{
  "request": { "hourly_rate": "9.50" },
  "before":  { "hourly_rate": "8.00" },
  "after":   { "hourly_rate": "9.50" }
}
```

- **`request`** — the body of the request: what was asked for
- **`before` and `after`** — the fields that changed, with their old and new values, whenever an
  existing row changes. A created row has only `after`, a deleted one only `before`
- **`after` holds what the server decided**, not only what was sent: a suggested absence amount, a
  recalculated shift time. Only the two together answer what a value was before a correction

## Who reads it

**Only the platform Administrator** — the feature `audit` exists on the platform level alone, with a
`view` right and no `edit` — see
[rights-and-roles](rights-and-roles.md#features-of-the-first-release). No organisation role reads
the log, the owner's included.

**Reading it is recorded.** It crosses the tenant boundary like any other administrator action.

## How long records live

**For good.** The volume is small — tens of thousands of records a year for a few coffee shops — and
the log is what replaces a month close and finer rights, so a question about a change years ago has
to have an answer. A job that removes old records may come later — see [_todo.md](../_todo.md).

**Personal data is kept as it is**, in the clear and for good: names, pay and absences of employees
are in the payloads. Each organisation is treated as an independent business, and the only reader
across them is the platform Administrator.
