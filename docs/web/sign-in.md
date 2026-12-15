---
title: Sign-in and Invitations
type: page
tags: [crew_system, web, ui, sign-in, invitations]
sources: []
related: [_index.md, platform.md, ../operations/access/authentication.md, ../operations/access/employees.md, ../operations/access/memberships.md]
updated: 2026-12-15
stable: false
---

# Sign-in and Invitations

Screens 1 and 2 of the [web](_index.md): signing in, accepting an invitation, registering an
organisation and choosing one. Built for a phone first. Decided 2026-12-13.

## Sign-in

`/sign-in` — a button for each provider that is on, Google and Apple; there is no other way in — see
[authentication](../operations/access/authentication.md#a-person).

After signing in:

- **An employee of one organisation** lands in it: in Mine when that is all they have, otherwise in
  the first section they may see
- **An employee of several organisations, or an administrator**, lands on
  [choosing an organisation](#choosing-an-organisation)
- **Neither** lands on a page that says they have access to no organisation and should ask their
  manager for an invitation

## An employee's invitation

`/invite/{code}` — links a user to an employee, see
[employees](../operations/access/employees.md#linking-and-unlinking-a-user).

- **Before signing in** the page says where it leads: "Coffee on Mira invites you as Anna Petrova",
  with the buttons of the providers that are on
- **After signing in** the user is linked to the employee and lands in the organisation as after an
  ordinary sign-in
- **Each failure has its own plain message**, with no technical detail:

  | Case | Message says |
  |---|---|
  | Expired | Ask for a new invitation |
  | Already used | It has been used |
  | This account is already another employee of the organisation | Sign in with another account or ask the manager |
  | The employee already has a user | It is already linked |

## Registering an organisation

`/register/{code}` — see
[registration_invitations](../operations/access/memberships.md#registration_invitations).

- **Before signing in**: an invitation to create an organisation, with the sign-in buttons
- **After signing in**: one field, the organisation's name, and Create. The organisation, its Owner
  role and the owner's employee are created in one transaction, and the owner lands in the
  organisation's Organisation section, to create the first point. A guided first-steps screen is left
  for later — see [_todo.md](../_todo.md)
- **Failures** as for an employee's invitation

## Choosing an organisation

`/orgs` — also where the switcher in the top bar leads.

- **An employee of several businesses** sees their organisations, each with their roles there
- **An administrator** sees every organisation of the platform with a search; those where they are an
  employee come first
- **Inside somebody else's organisation** — entered through a platform role only — a permanent bar
  says the administrator is acting as the platform and that their actions are recorded — see
  [audit](../operations/access/audit.md)
