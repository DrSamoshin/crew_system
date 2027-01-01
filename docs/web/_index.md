---
title: Web
type: topic-index
tags: [crew_system, web, ui, navigation]
sources: []
related: [../_index.md, ../first-feature.md, ../architecture.md, sign-in.md, organisation.md, staff.md, schedule.md, calendar.md, payroll.md, platform.md, ../operations/access/rights-and-roles.md, ../operations/overview/concept.md, ../_todo.md, design.md, design/_index.md, languages.md, costs.md, claude.md, stock.md, catalogue.md, sales.md, economics.md]
updated: 2027-01-01
stable: false
---

# Web

The screens of the web client for the [first feature](../first-feature.md): what each shows, what can
be done on it and which right each action needs. Decided 2026-12-13.

**How the screens look is decided by the mock-ups**, not by the implementer: they are the single
source of truth for the UI, as these pages are for behaviour. Tokens, components, patterns and how to
read the mock-ups are in [design](design.md); the files are in [design files](design/_index.md), and
every page below links its own under **Mock-ups**. The interface is in English and Russian — see
[languages](languages.md). Replaces "no mock-ups, layout is the
implementer's" of 2026-12-13. Decided 2026-12-17

## Screens

| # | Screen | Page |
|---|---|---|
| 1 | Sign-in, an employee's invitation, registering an organisation | [sign-in](sign-in.md) |
| 2 | Choosing an organisation | [sign-in](sign-in.md#choosing-an-organisation) |
| 3 | First steps of a new owner — none: an owner lands in the Points section, decided 2026-12-17 | [sign-in](sign-in.md#sign-in) |
| 4 | Points | [organisation](organisation.md#points) |
| 5 | Settings | [organisation](organisation.md#settings) |
| 6 | Roles | [organisation](organisation.md#roles) |
| 7 | Employees | [staff](staff.md) |
| 8 | The schedule of all points and of one | [schedule](schedule.md) |
| 9 | An employee's calendar | [calendar](calendar.md) |
| 10 | Payroll | [payroll](payroll.md) |
| 11 | My calendar and my pay | [calendar](calendar.md#my-calendar), [payroll](payroll.md#an-employees-calculation) |
| 12 | Platform administration | [platform](platform.md) |
| 13 | The month report, costs, equipment | [costs](costs.md) |
| 14 | Connecting Claude | [claude](claude.md) |
| 15 | The catalogue: cards, recipes, prices | [catalogue](catalogue.md) |
| 16 | Stock: balances, requests, orders to stock, shipments, counts, limits, purchasing | [stock](stock.md) |
| 17 | Sales: requests, a new order, in progress, shipments, completed, refunds | [sales](sales.md) |
| 18 | The economics of a month: the organisation, each point, discounts, the tax, VAT and the card fee | [economics](economics.md) |

## The frame

- **A top bar**: the current organisation with a switcher — shown only when there is more than one —
  and the user's menu with sign-out
- **A side menu of sections**, each shown only to whoever holds a right for it. The interface follows
  the rights, not a chosen mode — see
  [concept](../operations/overview/concept.md#who-uses-it)

| Section | Screens | Shown with |
|---|---|---|
| **Mine** | My calendar, my pay | Always, to an employee |
| **Schedule** | The schedule of all points, with a choice of one | `shifts` at any point |
| **Sales** | Tabs: Requests, In progress, Shipments, Completed, of a chosen point, and the button New order — see [sales](sales.md) | `sales` at any point |
| **Employees** | Tabs: Employees — list and cards, employees' calendars; Roles | `staff` or `roles`, each tab with its own |
| **Stock** | Tabs: Balances, Requests, Orders, Shipments, Counts, Limits, of a chosen point, and Purchasing of all of them — see [stock](stock.md) | `stock`, `inventory` or `purchasing` at any point |
| **Catalogue** | Tabs: Cards — with recipes and prices; Categories — see [catalogue](catalogue.md) | `catalog` |
| **Economics** | Tabs: Month report, Payroll, Costs, Equipment — see [payroll](payroll.md) and [costs](costs.md), each shown with its right. Profit and the month close join when built | `payroll` or `costs` |
| **Points** | List and cards | `points` |
| **Settings** | The organisation's settings | `settings` |
| **Platform** | Organisations, invitations, administrators, audit log | A platform role |

Settings and Platform stand apart at the bottom of the menu. **There is no Organisation section**: the
whole page already belongs to one organisation, named in the top bar. **Economics is the purpose of
the product** — every figure of the organisation is read there, and payroll is its first part. A
section groups screens only: page addresses stay as the API's, `/orgs/{org_id}/payroll` among them.
Decided 2026-12-17

Rights are in [rights-and-roles](../operations/access/rights-and-roles.md#features-of-the-first-release).
An action a person may not take is not shown; the server checks every action regardless.

## Addresses

**Page addresses repeat the API**: `/orgs/{org_id}/points/{point_id}/schedule` — see
[architecture](../architecture.md#api). A link sent to somebody opens in the same organisation, and
two tabs can show two organisations.

**A point is chosen inside a screen, not globally.** The schedule and payroll show the point chosen
there; whoever has one point sees it at once, with no choice.

**The schedule without a point is the schedule of all points**: `/orgs/{org_id}/schedule`, and it goes
straight to the point when there is only one — see [schedule](schedule.md#all-points). The menu links
there, so it needs no list of points. Decided 2026-12-14, all points 2026-12-25

## Devices

A barista opens an invitation and their calendar on a phone; a manager arranges the schedule and reads
payroll at a computer.

- **Sign-in, invitations and Mine are built for a phone first**
- **Every other section is built for a computer** and has to work on a phone, not necessarily
  comfortably
