---
title: Points, Settings and Roles
type: page
tags: [crew_system, web, ui, points, settings, roles]
sources: []
related: [_index.md, staff.md, ../operations/points/points.md, ../operations/organisation/organisations.md, ../operations/access/memberships.md, ../operations/access/rights-and-roles.md, platform.md]
updated: 2026-12-13
stable: false
---

# Points, Settings and Roles

Screens 4 to 6 of the [web](_index.md), in the Organisation section. Decided 2026-12-13.

## Points

`/orgs/{org_id}/points` — `points.view` to see, `points.edit` to change — see
[points](../operations/points/points.md).

- **The list**: name, address, status — opens on a date, working, closed since a date — and the
  current hours in short. Closed points are hidden by default
- **Creating a point**: name, address, timezone — the browser's by default — opening date and
  opening hours, set per weekday as open from and to, or closed
- **A point's card**:
  - **Name and address** change freely
  - **Timezone** changes only before the point opens: after that a change would move the boundaries
    of days already past
  - **Opening date** changes only while it is in the future
  - **Hours** — the current ones, "change from a date" (today or later) and their history
  - **Close the point** — a closing date of today or later, confirmed; refused while shifts exist on
    or after that date, which are named. **A closed point does not
    reopen**; a coffee shop working again is a new point
- **What a point sells and produces** — the capability flags — is not shown in the first feature;
  only selling needs it

## Settings

`/orgs/{org_id}/settings` — `settings.view` to see, `settings.edit` to change — see
[organisations](../operations/organisation/organisations.md#settings-are-columns-and-are-data).

- **Name** changes freely
- **Vacation norm** — the current one, "change from a date" (today or later) and its history, with a
  note that a new norm counts only from its date

Deactivating an organisation is not here: the platform does it — see [platform](platform.md).

## Roles

`/orgs/{org_id}/roles` — `roles.view` to see, `roles.edit` to change — see
[memberships](../operations/access/memberships.md#roles).

- **The list**: name, level (organisation or point), how many employees hold it now, default pay.
  Owner comes first, marked as a role whose rights do not change
- **Creating a role and its editor**:
  - **Name**
  - **Level** — organisation or point, chosen when the role is created and fixed after: whether it is
    given on points depends on it, and employees already hold it
  - **Rights**, grouped by feature, each as none, view or edit. Features of the role's level and below are
    offered: an organisation role gets organisation and point features — a `point.*` right in it
    reaches every point — and a point role gets point features only. A right the editor does not hold is shown disabled with a note: a role is assembled only
    from rights its author holds
  - **Default pay** — a salary, an hourly rate, both or neither, with a note that it is the default
    for new assignments and changes nobody's current pay
  - **Changing rights warns** how many employees hold the role and that the new rights apply to them
    at once
- **Removing a role**:
  - **A role nobody has ever held is deleted**
  - **A role with a history is archived**: it is no longer offered when roles are given, and the
    assignments it has run on to their end. It cannot be deleted, because past assignments and payroll
    refer to it
