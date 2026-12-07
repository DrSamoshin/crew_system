---
title: roles, role_rights, assignments, invitations
type: reference
tags: [crew_system, operations, entity, access, roles, rights]
sources: []
related: [_index.md, rights-and-roles.md, visibility.md, people.md, sessions.md, ../organisation/organisations.md, ../points/points.md, ../schema.md, ../_todo.md]
updated: 2026-11-19
stable: false
---

# roles, role_rights, assignments, invitations

The tables behind "a right says what it acts on, the level a role is bound to says how far it
reaches" — see [rights-and-roles](rights-and-roles.md).

## `roles`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `level` | `VARCHAR(16) NOT NULL` | `platform`, `org`, `point` or `device` |
| `org_id` | `UUID REFERENCES organisations(id)` | Null exactly when `level = 'platform'` |
| `name` | `VARCHAR(100) NOT NULL` | Unique on `(level, org_id, LOWER(name))` |
| `is_owner` | `BOOLEAN NOT NULL DEFAULT false` | The fixed Owner role, one per organisation |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- **Platform roles belong to the product**: Base and Administrator, seeded with the installation
- **Every other role belongs to an organisation.** A new organisation receives only Owner; roles for
  the organisation, for points and for devices are rows it creates
- **`level = 'point'` and `level = 'device'` are both bound to a point**, and are kept as separate
  levels so a person's role is never assigned to a device
- **Owner has `is_owner = true`**, holds every `org.*` and `point.*` right and is refused any edit.
  `UNIQUE (org_id) WHERE is_owner`
- **Saving a role validates its rights**: each exists in the catalogue and none sits above the role's
  level — a point or device role holds only `point.*`

## `role_rights`

| Column | Type | Notes |
|---|---|---|
| `role_id` | `UUID NOT NULL REFERENCES roles(id) ON DELETE CASCADE` | |
| `right` | `VARCHAR(64) NOT NULL` | A constant, e.g. `point.stock.edit` |

`PRIMARY KEY (role_id, right)`.

### A right is a constant, not a table

There is no `rights` table. **The set of rights is defined by the code that checks them**, and a
table would be a copy of a source of truth living somewhere else — a row nothing checks grants
nothing, and a check with no row can still be written.

What a table would have bought is the list an interface needs to let an owner assemble a role. That
list is served from the code, with names and grouping the database would not have carried anyway.

The cost is accepted: no referential integrity on the string, so a right removed from the code
leaves rows behind. They are inert, and a migration clears them.

## Assignments

One table per level, because each binds to a different kind of thing and referential integrity is
worth more than one table with a polymorphic target.

### `platform_assignments`

| Column | Type | Notes |
|---|---|---|
| `person_id` | `UUID NOT NULL REFERENCES people(id)` | |
| `role_id` | `UUID NOT NULL REFERENCES roles(id)` | A `platform` role |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

- `PRIMARY KEY (person_id, role_id)`
- **Base is written on a person's first sign-in**; Administrator is written by hand

### `org_assignments`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `person_id` | `UUID NOT NULL REFERENCES people(id)` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `role_id` | `UUID NOT NULL REFERENCES roles(id)` | An `org` role of the same organisation |
| `created_by` | `UUID REFERENCES people(id)` | Null for the founder of the organisation |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (person_id, org_id)` — one organisation role per person per organisation
- **An owner holds one row here and none at any point.** Their role already reaches every point

### `point_assignments`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `person_id` | `UUID NOT NULL REFERENCES people(id)` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | |
| `role_id` | `UUID NOT NULL REFERENCES roles(id)` | A `point` role of the point's organisation |
| `created_by` | `UUID NOT NULL REFERENCES people(id)` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (person_id, point_id)` — one point role per person per point
- **A manager of three points has three rows**

**Writing an assignment checks the assigner**: they hold every right of the role in that scope, and
`person_id` is not their own — see [rights-and-roles](rights-and-roles.md#nobody-grants-more-than-they-hold).

A device's role is a column on the device itself — see [devices](sessions.md#devices).

## `invitations`

A person cannot be found before they exist: email is not identity, and nobody has an account until
they sign in themselves. So an assignment starts as an invitation — a link or a code, the same shape
as the six digits that connect a tablet.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `point_id` | `UUID REFERENCES points(id)` | Null for an organisation role |
| `role_id` | `UUID NOT NULL REFERENCES roles(id)` | Its level matches whether `point_id` is set |
| `code` | `VARCHAR(32) NOT NULL UNIQUE` | Also what the link carries |
| `expires_at` | `TIMESTAMPTZ NOT NULL` | Days, not minutes — it is accepted by a person, not a device |
| `used_at` | `TIMESTAMPTZ` | |
| `created_by` | `UUID NOT NULL REFERENCES people(id)` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

- **Accepting it signs the person in and creates the assignment** the invitation names. There is no
  second step where somebody chooses what they granted
- **The creator is checked when it is created**, by the same rule as an assignment
- **Single use**, and revocable before it is used
- **It is a bearer credential.** Whoever holds the link gets the assignment, because there is nobody
  to bind it to: the invited person has no account yet, and binding it to an email would rest on a
  value that is deliberately not identity. Short life and single use are what limit the damage

## `registration_invitations`

An organisation is registered only by invitation from the platform. Decided 2026-11-19.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `code` | `VARCHAR(32) NOT NULL UNIQUE` | Also what the link carries |
| `expires_at` | `TIMESTAMPTZ NOT NULL` | |
| `used_at` | `TIMESTAMPTZ` | |
| `org_id` | `UUID REFERENCES organisations(id)` | The organisation it created, once used |
| `created_by` | `UUID NOT NULL REFERENCES people(id)` | A person holding `platform.orgs.invite` |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

- **Accepting it signs the person in, creates the organisation with its Owner role, and makes them
  its owner** in one transaction
- Single use and a bearer credential, for the same reasons as an invitation into a business
- What the first screens after registration are is not described — see [_todo.md](../../_todo.md)
