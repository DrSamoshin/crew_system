---
title: Access
type: topic-index
tags: [crew_system, operations, access]
sources: []
related: [../_index.md, authentication.md, rights-and-roles.md, visibility.md, users.md, employees.md, memberships.md, sessions.md, ../organisation/tenancy.md, ../staff/timesheet.md, ../schema.md, ../overview/scope.md, audit.md, claude.md]
updated: 2026-12-25
stable: false
---

# Access

Who anybody is — a person, a device or a guest — and what they may do and see on the platform, in
an organisation and at a point.

## Logic

- [authentication.md](authentication.md) — how a person, a tablet and a guest prove who they are
- [rights-and-roles.md](rights-and-roles.md) — three levels, view and edit per feature, scope by
  where a role is bound, device roles, and how a check runs in code
- [visibility.md](visibility.md) — which feature each money figure belongs to, and why price and
  cost are apart
- [claude.md](claude.md) — Claude reads the system for a user, under their rights; not built yet

## Tables

- [users, oauth_accounts](users.md) — an account on the platform: sign-in, platform roles, a guest
- [employees](employees.md) — somebody working for one organisation, linked to a user or not
- [roles, role_rights, assignments, invitations](memberships.md) — roles that are also positions,
  employees' roles with pay, points and schedules, invitations, registering an organisation
- [audit_records](audit.md) — every change, append-only, read only by the platform Administrator
- [connections, connection_organisations, authorisation_codes](claude.md#tables) — an outside application
  a user let in
- [sessions, devices, connection_codes](sessions.md) — what a browser and a tablet hold
