---
title: Platform Administration
type: page
tags: [crew_system, web, ui, platform, administration, audit]
sources: []
related: [_index.md, sign-in.md, organisation.md, ../operations/access/rights-and-roles.md, ../operations/access/memberships.md, ../operations/access/audit.md, ../operations/organisation/organisations.md, ../deployment.md, design.md, design/screens/platform/_index.md, design/screens/states/_index.md]
updated: 2026-12-18
stable: false
---

# Platform Administration

Screen 12 of the [web](_index.md): `/platform`, shown only to a platform role. Decided 2026-12-13.

## Organisations

`orgs.view` to see, `orgs.edit` to change.

- **The list**: name, created, status — working or deactivated — and the number of employees, with a
  search
- **Open** an organisation — entering it with the bar that marks somebody else's organisation — see
  [sign-in](sign-in.md#choosing-an-organisation)
- **Deactivate**, confirmed by typing the organisation's name: it stops a whole business.
  **Reactivate** is here too — deactivation removes nothing — see
  [organisations](../operations/organisation/organisations.md#rules)

## Registration invitations

`orgs.edit` — see [registration_invitations](../operations/access/memberships.md#registration_invitations).

- **Create** — a link and a code, valid for 14 days
- **The list** with each status: valid, used — linking the organisation it created — expired,
  revoked. A valid one can be revoked

## Administrators

`admins.view` to see, `admins.edit` to change.

- **The list** of current administrators
- **Appoint** — search users by name or email. A user exists only after signing in once
- **Remove** — never oneself and never the last administrator, or the platform is left with nobody
  to run it

The first administrator is granted by a command once — see [deployment](../deployment.md#one-time-setup).

## Audit log

`audit.view` — see [audit](../operations/access/audit.md).

- **Filters**: organisation, who acted, action, target, period; newest first
- **A record opens** to its request and to its before and after as a difference of fields
- **Reading the log is itself recorded**

## Mock-ups

How they look — read with [design](design.md). Behaviour stays as described above.

- [menu platform phone](design/screens/platform/menu-platform-phone.png)
- [platform administrators desktop](design/screens/platform/platform-administrators-desktop.png)
- [platform audit log desktop](design/screens/platform/platform-audit-log-desktop.png)
- [platform contact requests desktop](design/screens/platform/platform-contact-requests-desktop.png)
- [platform organisations desktop](design/screens/platform/platform-organisations-desktop.png)
- [platform organisations phone](design/screens/platform/platform-organisations-phone.png)
- [platform registration invitations desktop](design/screens/platform/platform-registration-invitations-desktop.png)
- [platform registration invitations phone](design/screens/platform/platform-registration-invitations-phone.png)
- [platform deactivate an organisation desktop](design/screens/states/platform-deactivate-an-organisation-desktop.png)
