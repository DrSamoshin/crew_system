---
title: people, oauth_accounts
type: reference
tags: [crew_system, operations, entity, access, identity, oauth]
sources: []
related: [_index.md, authentication.md, memberships.md, sessions.md, ../customers/identification.md, ../organisation/tenancy.md, ../schema.md, ../_todo.md, ../staff/absences.md, ../staff/events.md]
updated: 2026-09-20
stable: false
---

# people, oauth_accounts

## One table for everybody

A member of staff and a guest are **the same kind of row**. Both sign in with Google or Apple, and
both exist above the tenant — the documents say so in the same words, for
[staff](memberships.md) and for [customers](../customers/identification.md#a-customer-belongs-above-the-tenant).

What somebody *is* comes from what attaches to them: memberships make them staff, stamps and orders
make them a guest, and the same human can be both — a barista in one network who buys coffee in
another.

Two tables would duplicate that human and would need every query about staff to exclude guests. One
table follows the shape already used for products, where a row is not a type but a thing with
attachments.

## `people`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `display_name` | `VARCHAR(100) NOT NULL` | From the provider, editable |
| `email` | `VARCHAR(255)` | From the provider. **Not an identity key** |
| `is_active` | `BOOLEAN NOT NULL DEFAULT true` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- **A person is never deleted, only deactivated.** Orders, timesheets and memberships reference them
- **Email is not unique and is not identity.** Apple's private relay makes it unreliable, and
  matching people by it would merge strangers

## `oauth_accounts`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `person_id` | `UUID NOT NULL REFERENCES people(id)` | |
| `provider` | `VARCHAR(20) NOT NULL` | `google`, `apple` |
| `subject` | `VARCHAR(255) NOT NULL` | What the provider calls them |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (provider, subject)` — the only identity key there is
- A person may hold more than one, so a table rather than two columns on `people`
- **Nothing merges accounts automatically.** Signing in with Apple after Google produces a second
  person, not the same one. Whether a deliberate linking action exists is open — see
  [_todo.md](../_todo.md)

## Getting into a business

A person cannot be looked up before they exist, so they are invited rather than found: a link or a
code carrying an area and a role, accepted by signing in — see
[invitations](memberships.md#invitations).
