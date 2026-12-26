---
title: Claude
type: page
tags: [crew_system, web, ui, claude, consent]
sources: []
related: [_index.md, sign-in.md, staff.md, organisation.md, design.md, languages.md, ../operations/access/claude.md, ../operations/access/rights-and-roles.md, ../first-feature.md, design/screens/settings/_index.md]
updated: 2026-12-26
stable: false
---

# Claude

Connecting Claude to the system and seeing who has. What it may read is in
[claude](../operations/access/claude.md). Decided 2026-12-25, being built
since 2026-12-26 — see [first-feature](../first-feature.md#in-scope).

## Consent

`/oauth/authorize` — opened by Claude, not from a menu. A user not signed in signs in first and comes
back here.

- **Who asks and where it returns**: the application's name and the host of its return address
- **As whom**: the user's name, with "Not you?" that signs out and asks again
- **What it will read**: the organisations where the user holds `claude`, and one line — everything you
  see there, pay included. **What it cannot do**: change anything
- **Allow** and **Cancel**; both return to the application
- **With `claude` in no organisation** there is nothing to allow: the page says to ask the owner for the
  right. **An unknown application or return address** is refused here and never sent back,
  and so is an invalid request from a known one, such as one without PKCE: the person reads what
  happened. Decided 2026-12-26
- **These two states have no mock-ups of their own.** A refusal looks as a failed invitation does: "Claude
  cannot connect" and the reason. With nothing to allow, a warning stands in place of the
  organisations, with Cancel and no Allow. Decided 2026-12-26

## My Claude

`/me/claude` — from the user's menu, shown to whoever holds `claude` in any organisation.

- **How to connect**: the address with Copy, and three steps
- **Connections**: the application, since when, last used, the organisations it reads; Disconnect,
  confirmed

## On an employee's card

Beside the account on [the card](staff.md#an-employees-card), and only while their Claude reads this
organisation: **since when and last used**, and with `staff.edit` Disconnect, confirmed. It is one
block however many applications they connected — the earliest since, the latest last used — and
Disconnect closes the organisation to all of them. Decided 2026-12-26. The
confirmation says that the employee can connect again while a role of theirs holds `claude`. Nothing
is connected here: everybody connects their own, from My Claude.

The right itself is given in the [role editor](organisation.md#roles), as every other: None or View.

## Mock-ups

How they look — read with [design](design.md). Behaviour stays as described above.

- [claude consent desktop](design/screens/settings/claude-consent-desktop.png)
- [claude consent phone](design/screens/settings/claude-consent-phone.png)
- [claude my connections desktop](design/screens/settings/claude-my-connections-desktop.png)
- [claude my connections phone](design/screens/settings/claude-my-connections-phone.png)
- [claude on an employee card desktop](design/screens/settings/claude-on-an-employee-card-desktop.png)
- [claude on an employee card phone](design/screens/settings/claude-on-an-employee-card-phone.png)
