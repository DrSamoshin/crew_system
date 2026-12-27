---
title: audit_records
type: reference
tags: [crew_system, operations, entity, access, audit]
sources: []
related: [claude.md, _index.md, rights-and-roles.md, employees.md, users.md, memberships.md, sessions.md, ../schema.md, ../../first-feature.md, ../../architecture.md, ../../deployment.md, ../_todo.md, authentication.md, ../../web/platform.md, ../stock/inventory.md]
updated: 2026-12-26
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
- **One request, one record**, except connecting and disconnecting Claude: a connection reads several
  organisations, and a record is written for each — see [claude](claude.md#disconnecting). Decided
  2026-12-26
- **What follows from a request without being its operation has a name of its own**: a Claude connection
  that ends by itself is `claudeDisconnected`. Decided 2026-12-26
- **Signing in, signing out and accepting an invitation are recorded**; a first sign-in also records
  the user it creates. **Refreshing a token is not**: it changes no data of the business and would be
  a record per person per hour. Decided 2026-12-13

## `audit_records`

**A column only for what the log is searched by** — organisation, who acted, action, target, period;
everything else about an event is in the payload. Decided 2026-12-13, so the log depends on no other
table but organisations and users, and a new detail needs no migration.

**Who acted is read as a list of its own**: the users with records in the log, within an organisation
when one is chosen, by name — the platform screen's filter chooses from it rather than from every user.
See [platform](../../web/platform.md#audit-log). Decided 2026-12-20.

**The actions are read as a list too**: the actions with records in the log, within an organisation
when one is chosen — the action filter chooses from it, so it holds every action recorded and only
those. Decided 2026-12-20.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `occurred_at` | `TIMESTAMPTZ NOT NULL` | |
| `org_id` | `UUID REFERENCES organisations(id)` | The organisation acted in; null for platform actions |
| `user_id` | `UUID REFERENCES users(id)` | Set when a user acted |
| `action` | `VARCHAR(100) NOT NULL` | The `operationId`, or the name of a system command |
| `target_type` | `VARCHAR(50)` | The table of the row the operation is about |
| `target_id` | `UUID` | That row |
| `payload` | `JSONB NOT NULL` | Everything else — see below |

- **Append-only, enforced by the database.** A trigger created by a migration refuses `UPDATE`,
  `DELETE` and `TRUNCATE` on this table, whoever sends them. Privileges could not do it: the
  application applies its own migrations, so its database role owns the table, and an owner holds
  every privilege. The trigger could only be dropped by a migration, and a migration is a task the
  owner approves. Decided 2026-12-13
- **No `updated_at`.** A record is never changed, which is the one exception to the convention of
  the schema — see [schema](../schema.md#conventions)
- **Two references only, never cascaded**: organisations and users are never deleted, so a record
  always points at something. Employees, points and devices appear by id in the payload, with no
  reference — devices are not built yet, and the log needs no migration when they are

### The payload

One JSONB field, so the log's schema does not change with every operation:

```json
{
  "actor": { "kind": "user", "employee_id": "c4e9…", "via_platform_role": false },
  "point_id": null,
  "request_id": "01JF…",
  "request": { "hourly_rate": "9.50", "from": "2026-12-01" },
  "before": {
    "employee_roles/7f3a…": { "ends_on": null }
  },
  "after": {
    "employee_roles/7f3a…": { "ends_on": "2026-11-30" },
    "employee_roles/b21c…": { "hourly_rate": "9.50", "starts_on": "2026-12-01" }
  }
}
```

**One operation is one record**, however many rows it changes — accepting a registration
invitation creates five, a change of a role from a date closes one row and opens another. `before` and `after` are keyed by
`<table>/<id>` for every row changed, and the record's `target` is the row the operation is about.
Decided 2026-12-13. **Every table therefore has an `id UUID PRIMARY KEY`**; a link table's natural
key, such as `(user_id, role_id)`, is a `UNIQUE` constraint beside it — one key format in the log
for every row, kept for good — see [schema](../schema.md).

- **`actor`** — `kind` is `user`, `device` or `system`; for a user, the employee they acted as and
  whether the right came from a platform role (an administrator inside somebody else's
  organisation); for a device, its id
- **`point_id`** — the point acted at, when there is one; **`request_id`** — ties the record to the
  request's logs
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
