---
title: Sign-in and Invitations
type: page
tags: [crew_system, web, ui, sign-in, invitations]
sources: []
related: [_index.md, platform.md, ../operations/access/authentication.md, ../operations/access/employees.md, ../operations/access/memberships.md, ../_todo.md, design.md, design/screens/sign-in/_index.md, design/screens/states/_index.md, languages.md]
updated: 2026-12-19
stable: false
---

# Sign-in and Invitations

Screens 1 and 2 of the [web](_index.md): signing in, accepting an invitation, registering an
organisation and choosing one. Built for a phone first. Decided 2026-12-13.

## Sign-in

`/sign-in` — a button for each provider that is on, Google and Apple; there is no other way in — see
[authentication](../operations/access/authentication.md#a-person).

**Terms of Service and Privacy Policy.** Under the buttons a line says that by continuing the person
agrees to both, each a link. Both are public pages of their own, open without signing in:
`/terms` and `/privacy`. Their texts are not written yet — see [_todo.md](../_todo.md). Decided
2026-12-17.

**Built now with a placeholder** (2026-12-19): both pages exist and show "This document is being
prepared." Each text is read from a Markdown file in the repository, so the real text replaces the
placeholder without a code change. **The consent line under the buttons is not shown while either
page holds the placeholder** — agreeing to an empty document means nothing

**In English only** (2026-12-19): one Markdown file per document, the same text in both interface
languages. The consent line and the pages' own frame are translated like any other text; the
document itself is not — see [languages](languages.md#what-is-translated)

**A sign-in that failed** comes back as `?error=<code>` on this page, or on the invitation or
registration page it started from: the sentence for the code is shown above the buttons, in the
current language, and the buttons stay to try again — see
[authentication](../operations/access/authentication.md#the-sign-in-flow). Decided 2026-12-19

**A business that wants Crew** has no way to register itself — an organisation is registered only by
invitation. Under the sign-in card a line leads such a business to the
[contact form](#the-contact-form). Decided 2026-12-17. **Not in the current release**: the line is not
shown until the contact form is built

After signing in:

- **A platform administrator** lands in Platform administration — see [platform](platform.md) —
  whether or not they are also an employee somewhere. Decided 2026-12-17
- **An employee of one organisation** lands in it
- **An employee of several organisations** lands on
  [choosing an organisation](#choosing-an-organisation)
- **Neither** lands on a page that says they have access to no organisation and should ask their
  manager for an invitation. The page names the account: "Signed in as <email>", the email from
  [`GET /v1/me`](../operations/access/users.md#users), without the provider; with no email the line
  is not shown. Decided 2026-12-19

Entering an organisation — after signing in, from the choice or from the switcher — lands in a
section, and there is no home page or guided first steps. Decided 2026-12-17:

- **An owner** — holding the organisation's Owner role — lands in the Points section
- **Anybody else** lands in the first section they may see, and in Mine when that is all they have

**Language** — the switcher "English · Русский" sits at the bottom of every screen before signing
in, including an invitation and the Terms and Privacy pages — see [languages](languages.md)

## The contact form

**Planned, not in the current release** (2026-12-19): neither the form, nor the line leading to it,
nor the Requests section of the platform is built until the backend for requests is designed — see
[_todo.md](../_todo.md). The mock-ups stay as the design for then.

`/contact` — public, no sign-in. Two fields, both required:

- **Company** — the legal entity's name, free text
- **Phone** — with the country code

Sending it shows that the request is sent and the Crew team will call back. The form only collects
the request; the platform then sends a [registration invitation](#registering-an-organisation) as
usual. Where the platform reads the requests, and a trial access offered from the form, are open —
see [_todo.md](../_todo.md). Decided 2026-12-17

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
  Points section, as an owner always does
- **Failures** as for an employee's invitation

## Choosing an organisation

`/orgs` — also where the switcher in the top bar leads.

- **An employee of several businesses** sees their organisations, each with their roles there
- **An administrator** sees every organisation of the platform with a search; those where they are an
  employee come first
- **The initials of an organisation** are in the accent colour where the user is an employee, and
  neutral where they are not — an administrator sees at once which organisations are somebody
  else's. The mock-up's other colours are only illustration. Decided 2026-12-19
- **Inside somebody else's organisation** — entered through a platform role only — a permanent bar
  says the administrator is acting as the platform and that their actions are recorded — see
  [audit](../operations/access/audit.md)

## Mock-ups

How they look — read with [design](design.md). Behaviour stays as described above.

- [choose organisation administrator desktop](design/screens/sign-in/choose-organisation-administrator-desktop.png)
- [choose organisation administrator phone](design/screens/sign-in/choose-organisation-administrator-phone.png)
- [choose organisation employee desktop](design/screens/sign-in/choose-organisation-employee-desktop.png)
- [choose organisation employee phone](design/screens/sign-in/choose-organisation-employee-phone.png)
- [contact form desktop](design/screens/sign-in/contact-form-desktop.png)
- [contact form phone](design/screens/sign-in/contact-form-phone.png)
- [contact form sent phone](design/screens/sign-in/contact-form-sent-phone.png)
- [create organisation desktop](design/screens/sign-in/create-organisation-desktop.png)
- [create organisation phone](design/screens/sign-in/create-organisation-phone.png)
- [invitation desktop](design/screens/sign-in/invitation-desktop.png)
- [invitation error desktop expired](design/screens/sign-in/invitation-error-desktop-expired.png)
- [invitation error phone expired](design/screens/sign-in/invitation-error-phone-expired.png)
- [invitation errors texts](design/screens/sign-in/invitation-errors-texts.png)
- [invitation linking phone](design/screens/sign-in/invitation-linking-phone.png)
- [invitation phone](design/screens/sign-in/invitation-phone.png)
- [no access desktop](design/screens/sign-in/no-access-desktop.png)
- [no access phone](design/screens/sign-in/no-access-phone.png)
- [registration desktop](design/screens/sign-in/registration-desktop.png)
- [registration errors texts](design/screens/sign-in/registration-errors-texts.png)
- [registration phone](design/screens/sign-in/registration-phone.png)
- [sign in desktop failed](design/screens/sign-in/sign-in-desktop-failed.png)
- [sign in desktop](design/screens/sign-in/sign-in-desktop.png)
- [sign in phone failed](design/screens/sign-in/sign-in-phone-failed.png)
- [sign in phone russian](design/screens/sign-in/sign-in-phone-russian.png)
- [sign in phone](design/screens/sign-in/sign-in-phone.png)
- [terms of service desktop](design/screens/sign-in/terms-of-service-desktop.png)
