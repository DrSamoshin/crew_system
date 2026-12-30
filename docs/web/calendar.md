---
title: Calendars
type: page
tags: [crew_system, web, ui, calendar, absences, events]
sources: []
related: [_index.md, staff.md, schedule.md, payroll.md, ../operations/staff/calendar.md, ../operations/staff/absence.md, ../operations/staff/events.md, design.md, design/screens/organisation/_index.md, design/screens/states/_index.md, design/screens/calendar/_index.md, design/screens/mine/_index.md]
updated: 2026-12-30
stable: false
---

# Calendars

Screens 9 and 11 of the [web](_index.md): an employee's calendar, and one's own. What a calendar holds
is in [calendar](../operations/staff/calendar.md). Decided 2026-12-13.

## An employee's calendar

`/orgs/{org_id}/staff/{employee_id}/calendar` — `staff.view` to see; amounts need `payroll.view`.

**A month as a grid**, chosen as [any period](design.md#choosing-a-period). Each day shows:

- **Shifts** — point, role, time, and the marks late, left early or did not come; with `payroll.view`
  what it is worth: the amount by the hour or per shift, "In the salary" or "No pay". Every working
  day is a shift, a salary's too — weekly salary days are gone since 2026-12-20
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
  the suggested amount with `payroll.view`, and any shifts in the way, each with what will happen to
  it: one already started becomes "did not come", a later one is removed. One button clears them and
  saves the absence — see [absence](../operations/staff/absence.md#an-absence-blocks-shifts). Without
  `shifts.edit` at a shift's point the shift is named with "Ask who arranges shifts at <point>" —
  no names, since the product has no point manager and does not show who holds which right — and the
  absence cannot be saved. Decided 2026-12-18, wording 2026-12-19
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

**The vacation balance is shown too** — accrued, used, left — with no right: an employee plans their
own vacation by it. Decided 2026-12-18

## Mock-ups

How they look — read with [design](design.md). Behaviour stays as described above.

- [edit absence set a sick leave amount desktop](design/screens/calendar/edit-absence-set-a-sick-leave-amount-desktop.png)
- [employees add absence desktop](design/screens/calendar/employees-add-absence-desktop.png)
- [employees add absence shifts cleared on save phone](design/screens/calendar/employees-add-absence-shifts-cleared-on-save-phone.png)
- [employees add event desktop](design/screens/calendar/employees-add-event-desktop.png)
- [employees add event participants desktop](design/screens/calendar/employees-add-event-participants-desktop.png)
- [employees add event participants phone](design/screens/calendar/employees-add-event-participants-phone.png)
- [employees add event phone](design/screens/calendar/employees-add-event-phone.png)
- [employees employee calendar desktop](design/screens/calendar/employees-employee-calendar-desktop.png)
- [employees employee calendar phone](design/screens/calendar/employees-employee-calendar-phone.png)
- [event edit or delete phone](design/screens/calendar/event-edit-or-delete-phone.png)
- [mine my calendar desktop](design/screens/mine/mine-my-calendar-desktop.png)
- [mine my calendar phone](design/screens/mine/mine-my-calendar-phone.png)
