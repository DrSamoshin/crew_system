---
title: events, event_participants
type: reference
tags: [crew_system, operations, entity, staff, events, calendar]
sources: []
related: [_index.md, calendar.md, shifts.md, absence.md, ../access/employees.md, ../access/rights-and-roles.md, ../schema.md, ../_todo.md, ../../web/calendar.md]
updated: 2026-12-07
stable: false
---

# events, event_participants

Something work-related an employee has to attend — a training, a meeting, a tasting. A name and a time
chosen by the manager, and the employees taking part. Decided 2026-12-02.

**An event carries no money.** It is not part of anybody's pay and enters no report. Work at an
event that is paid is a [shift](shifts.md), arranged as usual.

**An event belongs to no point.** It has an optional address instead, because it may take place
anywhere — a supplier, a training centre, one of the points.

**It blocks nothing.** An event may overlap a shift or another event; it is information for the
employees in it.

The `edit` right of the events feature of the organisation — `org.events.edit` — creates and changes
events, see [rights-and-roles](../access/rights-and-roles.md). A participant sees the events they
take part in, whatever else they hold — see [calendar](calendar.md).

## `events`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `name` | `VARCHAR(200) NOT NULL` | Free text chosen by the manager |
| `starts_at` | `TIMESTAMPTZ NOT NULL` | |
| `ends_at` | `TIMESTAMPTZ NOT NULL` | |
| `address` | `TEXT` | Optional, free text |
| `created_by` | `UUID NOT NULL REFERENCES users(id)` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `CHECK (ends_at > starts_at)`
- **There is no list of event types.** The name is the whole description, so nothing has to be
  configured before the first event
- **Not bound to the period rule.** It carries no money, so a closed month has nothing in it to
  protect

## `event_participants`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `event_id` | `UUID NOT NULL REFERENCES events(id)` | |
| `employee_id` | `UUID NOT NULL REFERENCES employees(id)` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (event_id, employee_id)`
- **A participant holds a valid role in the event's organisation** on the day it starts, checked
  on write — see [employee_roles](../access/memberships.md#employee_roles)
- **Deleted with the event**, and an event with no participants is allowed — it may be planned before
  employees are chosen
