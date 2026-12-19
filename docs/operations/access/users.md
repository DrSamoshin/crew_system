---
title: users, oauth_accounts
type: reference
tags: [crew_system, operations, entity, access, identity, oauth]
sources: []
related: [_index.md, employees.md, memberships.md, sessions.md, authentication.md, ../customers/identification.md, ../customers/loyalty-programmes.md, ../selling/orders.md, ../organisation/tenancy.md, ../schema.md, ../_todo.md, ../staff/shifts.md, rights-and-roles.md, ../economics/periods.md, audit.md]
updated: 2026-12-19
stable: false
---

# users, oauth_accounts

A user is an account on the platform: somebody who signs in with Google or Apple. Being staff of a
business is not a property of a user — it is an [employee](employees.md) of that business, linked to
the user. Decided 2026-12-03, replacing one `people` table for staff and guests alike.

## A user and an employee are different things

| | User | Employee |
|---|---|---|
| **Belongs to** | The platform, above every tenant | One organisation |
| **Exists because** | Somebody signed in | A business hired somebody |
| **Holds** | Sign-in, platform roles, a guest's orders and stamps | Roles, pay, shifts, absences, a calendar |

- **An employee may have no user.** A barista who never signs in is still scheduled and paid
- **A user may have no employee.** A guest is a user and nothing else
- **One human in two businesses** is one user linked to two employees, one in each. Each business
  sees only its own employee — see [tenancy](../organisation/tenancy.md)

A guest needs no second entity: being a customer of a business is having orders and stamps there —
see [identification](../customers/identification.md).

## `users`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `display_name` | `VARCHAR(100) NOT NULL` | From the provider, editable |
| `email` | `VARCHAR(255)` | From the provider. **Not an identity key** |
| `is_active` | `BOOLEAN NOT NULL DEFAULT true` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- **Created only by signing in.** Nobody creates a user for somebody else; a business creates an
  employee instead
- **A user is never deleted, only deactivated.** Orders, sessions and audit records reference them
- **Email is not unique and is not identity.** Apple's private relay makes it unreliable, and
  matching users by it would merge strangers
- **Every `created_by` and every "who did it" column references a user**: an action is taken by
  whoever is signed in

**`GET /v1/me` answers who is signed in**: the user's `id`, `display_name` and `email` (absent when
the provider gave none; with Apple it may be a private relay address), nothing about any
organisation. The email is only shown — it never identifies the user. The web shows the name and its initials in the user menu, the same in every
organisation and for a platform administrator. It is the place for anything about the user
themselves added later; what concerns an organisation stays under `/v1/orgs/{org_id}/me/`. Decided
2026-12-19

## `oauth_accounts`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `user_id` | `UUID NOT NULL REFERENCES users(id)` | |
| `provider` | `VARCHAR(20) NOT NULL` | `google`, `apple` |
| `subject` | `VARCHAR(255) NOT NULL` | What the provider calls them |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (provider, subject)` — the only identity key there is
- A user may hold more than one, so a table rather than two columns on `users`
- **Nothing merges accounts automatically.** Signing in with Apple after Google produces a second
  user, not the same one. Whether a deliberate linking action exists is open — see
  [_todo.md](../_todo.md)

## Getting into a business

A user cannot be looked up before they exist, so a business does not search for them. It creates an
[employee](employees.md) and sends that employee an invitation; whoever accepts it signs in and
becomes the employee's user — see [invitations](memberships.md#invitations).
