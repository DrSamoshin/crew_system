---
title: Calendars
type: page
tags: [crew_system, web, ui, calendar, absences, events]
sources: []
related: [_index.md, staff.md, schedule.md, payroll.md, ../operations/staff/calendar.md, ../operations/staff/absence.md, ../operations/staff/events.md]
updated: 2026-12-15
stable: false
---

# Calendars

Screens 9 and 11 of the [web](_index.md): an employee's calendar, and one's own. What a calendar holds
is in [calendar](../operations/staff/calendar.md). Decided 2026-12-13.

## An employee's calendar

`/orgs/{org_id}/staff/{employee_id}/calendar` — `staff.view` to see; amounts need `payroll.view`.

**A month as a grid.** Each day shows:

- **Salary days** — the role and its hours by schedule
- **Shifts** — point, role, time, and the marks late, left early or did not come; the amount with
  `payroll.view`
- **Absences** — the kind; the amount with `payroll.view`. A sick leave with no amount yet is marked
  as waiting for one
- **Events** — name and time

**The header** shows the vacation balance — accrued, used, left — with `absences.view`, since it holds
no money; and, with `payroll.view`, a link to the month's [calculation](payroll.md#an-employees-calculation).

### Adding an absence

`absences.edit` — see [absence](../operations/staff/absence.md#three-kinds).

- **Kind and dates**
- **Before saving** the screen shows the balance on the vacation's first day and what remains after it
  — "by 1 March 16 days accrued; 2 left after this vacation" — and warns if it goes negative
  ([absence](../operations/staff/absence.md#the-vacation-balance)) —
  the suggested amount with `payroll.view`, and any shifts in the way. It cannot be saved until those
  shifts are removed
- **Changing or deleting** an absence is done here too. The amount changes only with `payroll.edit`

### Adding an event

`events.edit` — see [events](../operations/staff/events.md).

- **Name, start, end, address**
- **Participants** — this employee by default, others can be added
- The event shows in every participant's calendar and can be changed or deleted from any of them —
  see [events](../operations/staff/events.md). There is no separate list of events
- **Participants the reader cannot see** among the staff are shown as a count and kept on save:
  `events.edit` already decides every event's participants. Decided 2026-12-15

## My calendar

`/orgs/{org_id}/me/calendar` — in Mine, for every employee, with no right.

The same view **with no actions** and **always with amounts**: an employee sees their own pay without
any right — see [visibility](../operations/access/visibility.md#an-employee-always-sees-themselves).
Built for a phone first.
