---
title: sessions, devices, connection_codes
type: reference
tags: [crew_system, operations, entity, access, sessions, devices]
sources: []
related: [_index.md, authentication.md, rights-and-roles.md, memberships.md, users.md, employees.md, ../points/points.md, ../schema.md, ../_todo.md, audit.md, ../../architecture.md]
updated: 2026-12-13
stable: false
---

# sessions, devices, connection_codes

Two subjects hold something long-lived: a person in a browser, and a tablet standing at a counter.
They are kept apart because they live differently — a browser session expires and is forgotten, an
installation lasts until somebody revokes it and carries a label so a manager knows which tablet
they are revoking.

**No table stores a token.** Each keeps a hash, so a leaked database is not a set of working
credentials.

## `sessions`

A user signed in — see [authentication](authentication.md). The session holds the refresh token;
the access token is a short-lived JWT that is not stored anywhere — see
[authentication](authentication.md#a-person).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `user_id` | `UUID NOT NULL REFERENCES users(id)` | |
| `refresh_hash` | `VARCHAR(64) NOT NULL` | |
| `expires_at` | `TIMESTAMPTZ NOT NULL` | |
| `revoked_at` | `TIMESTAMPTZ` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

- **Refresh rotates**: each use writes the new token's hash over the old one in the same row and moves
  `expires_at` 30 days on; no row is added. **A used refresh token is simply refused** — the person
  signs in again. Two tabs refreshing at once can sign somebody out; that is accepted. Decided
  2026-12-13
- A session belongs to a user, not to an organisation. Which organisation they are acting in — and so
  which of their employees they act as — is
  chosen after signing in and is not stored here

## `devices`

A tablet that has been connected to a point.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | The point it belongs to |
| `role_id` | `UUID NOT NULL REFERENCES roles(id)` | A `device` role of the point's organisation |
| `label` | `VARCHAR(100) NOT NULL` | "Front counter" — what a manager sees when revoking |
| `refresh_hash` | `VARCHAR(64) NOT NULL` | |
| `last_seen_at` | `TIMESTAMPTZ` | |
| `revoked_at` | `TIMESTAMPTZ` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

- **Revocation works both ways**: the device can end itself, and a manager can end it from the web.
  The second is why a label exists — a lost tablet is revoked by somebody who is not holding it
- **A point may have several devices**, each with its own role — see
  [rights-and-roles](rights-and-roles.md#devices). Changing the role takes effect on the device's
  next request
- No person is recorded here. An action on a device records the device and the time; who was working
  is read from shifts — see [authentication](authentication.md#who-was-at-the-counter)

## `connection_codes`

Six digits typed into a tablet once, to turn it into a device.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | |
| `role_id` | `UUID NOT NULL REFERENCES roles(id)` | The device role the new device receives |
| `code` | `CHAR(6) NOT NULL` | |
| `expires_at` | `TIMESTAMPTZ NOT NULL` | A minute or two |
| `used_at` | `TIMESTAMPTZ` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

- **Single use.** Consumed on success and never replayed
- Short-lived and rate-limited per point, because six digits are guessable given time and attempts
- The lifetime and the limit are [configuration](../../configuration.md), not columns
