---
title: Platform Administration
type: page
tags: [crew_system, web, ui, platform, administration, audit]
sources: []
related: [_index.md, sign-in.md, organisation.md, ../operations/access/rights-and-roles.md, ../operations/access/memberships.md, ../operations/access/audit.md, ../operations/organisation/organisations.md, ../deployment.md, design.md, design/screens/platform/_index.md, design/screens/states/_index.md]
updated: 2026-12-20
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

- **Filters**: organisation, who acted, action, target, period; newest first. Decided 2026-12-20:
  - **Applied without an Apply button**, since every read is recorded: a list or the period applies
    on choosing; the Target field applies on Enter or on leaving it, never per keystroke
  - **Target is the id of a row**, matched exactly against the record's target; the field's hint is
    "Target id". The type of the target is not a filter of its own: the action covers it
  - **Who acted is a list with a search by name** of the users who have records in the log, within
    the chosen organisation when one is chosen; it filters by the user's id. The list needs an API
    read of its own
  - **The action is a list** of the actions that have records in the log, within the chosen
    organisation when one is chosen, read from the API like who acted: neither a fixed list that
    drifts from `api/openapi.yaml` nor only the actions of the records shown
  - **The period is a range picker**: one field opening a calendar, read once when both ends are
    chosen, never per date typed; presets beside the calendar — Today, Last 7 days, Last 30 days,
    This month — apply on one click; a fifth, Any time, clears the period back to the whole log, as
    "All organisations", "Anyone" and "All actions" clear the other filters
  - **Clicking a record's target or who acted** sets that filter: the history of one row or one person
    without copying an id
- **A record opens** to its request and to its before and after as a difference of fields
- **Reading the log is itself recorded**

## Mock-ups

How they look — read with [design](design.md). Behaviour stays as described above.

- [menu platform phone](design/screens/platform/menu-platform-phone.png)
- [platform administrators desktop](design/screens/platform/platform-administrators-desktop.png)
- [platform audit log desktop](design/screens/platform/platform-audit-log-desktop.png)
- [platform contact requests desktop](design/screens/platform/platform-contact-requests-desktop.png)
- [platform deactivate an organisation desktop](design/screens/platform/platform-deactivate-an-organisation-desktop.png)
- [platform organisations desktop](design/screens/platform/platform-organisations-desktop.png)
- [platform organisations phone](design/screens/platform/platform-organisations-phone.png)
- [platform registration invitations desktop](design/screens/platform/platform-registration-invitations-desktop.png)
- [platform registration invitations phone](design/screens/platform/platform-registration-invitations-phone.png)
