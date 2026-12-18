---
title: A Point's Schedule
type: page
tags: [crew_system, web, ui, schedule, shifts]
sources: []
related: [_index.md, staff.md, calendar.md, ../operations/staff/timesheet.md, ../operations/staff/shifts.md, ../operations/points/points.md, ../operations/staff/absence.md, design.md, design/screens/organisation/_index.md, design/screens/states/_index.md]
updated: 2026-12-18
stable: false
---

# A Point's Schedule

Screen 8 of the [web](_index.md): `/orgs/{org_id}/points/{point_id}/schedule`. `shifts.view` to see,
`shifts.edit` to change; amounts need `payroll.view`. Decided 2026-12-13.

**The point** is chosen among those where the person holds `shifts`; with one point there is no
choice. The menu opens `/orgs/{org_id}/schedule`, which asks for the point or goes straight to the
only one — see [addresses](_index.md#addresses).

- **Every point where the person holds `shifts` is offered**, whether the right comes from a role at
  the point or from an organisation role — no `points.view` needed — each with its name, hours and
  timezone. Decided 2026-12-15
- **Times are on the point's clock**: the week, its days, the hours, the spans and every assignment
  are in the point's [timezone](../operations/points/points.md), never the browser's, so a manager in
  another zone sees what the staff see. Decided 2026-12-15

## A week as a grid

- **Columns are the seven days.** Above each, the point's hours in force that day and, once a shift
  exists, its span — see [timesheet](../operations/staff/timesheet.md). A day the hours mark as closed
  is shaded but can still be assigned: hours only suggest a time, they forbid nothing
- **Rows are the employees who can work at the point**: everybody holding a role with an hourly rate
  at this point, or an organisation role with an hourly rate
- **A cell** holds the assignment or assignments — time and role. An absence fills the cell and
  blocks it; an event that day is marked

## Actions

- **Assign**: tapping a cell fills in the role when there is one and the time from the point's hours
  for that day, both editable. It is refused — with the reason — on a day of absence, when it overlaps
  another assignment of the employee at any point or the hours of their salary schedule, or when the
  role is not valid that day — see
  [shifts](../operations/staff/shifts.md#shift_assignments)
- **Record what happened**, on the day of the shift or later — see
  [shifts](../operations/staff/shifts.md#shift_assignments):
  - **Late** and **Left early** — asks for the actual time; both can be marked on one assignment
  - **Did not come** — the assignment becomes `missed`: zero hours, the plan kept
  - **Change the time** with no mark — a change by agreement, no fault recorded
  - Marked assignments are visible in the grid
- **No copying and no recurring shifts** for now: every assignment is arranged on its own; either is
  added when it is needed
- **Amounts** — each assignment's cost and the day's total — only with `payroll.view`
- **Past weeks can be edited**, since there is no month close; every change is in the
  [audit log](../operations/access/audit.md)

## Mock-ups

How they look — read with [design](design.md). Behaviour stays as described above.

- [schedule a future shift change or remove phone](design/screens/organisation/schedule-a-future-shift-change-or-remove-phone.png)
- [schedule assign a shift desktop](design/screens/organisation/schedule-assign-a-shift-desktop.png)
- [schedule assign a shift refused phone](design/screens/organisation/schedule-assign-a-shift-refused-phone.png)
- [schedule point day phone](design/screens/organisation/schedule-point-day-phone.png)
- [schedule point week desktop](design/screens/organisation/schedule-point-week-desktop.png)
- [schedule record what happened desktop](design/screens/organisation/schedule-record-what-happened-desktop.png)
- [empty a week with no shifts phone](design/screens/states/empty-a-week-with-no-shifts-phone.png)
- [schedule choose a point desktop](design/screens/states/schedule-choose-a-point-desktop.png)
