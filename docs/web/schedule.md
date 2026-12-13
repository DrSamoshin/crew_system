---
title: A Point's Schedule
type: page
tags: [crew_system, web, ui, schedule, shifts]
sources: []
related: [_index.md, staff.md, calendar.md, onboarding.md, ../operations/staff/timesheet.md, ../operations/staff/shifts.md, ../operations/points/points.md, ../operations/staff/absence.md]
updated: 2026-12-13
stable: false
---

# A Point's Schedule

Screen 8 of the [web](_index.md): `/orgs/{org_id}/points/{point_id}/schedule`. `shifts.view` to see,
`shifts.edit` to change; amounts need `payroll.view`. Decided 2026-12-13.

**The point** is chosen among those where the person holds `shifts`; with one point there is no
choice.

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
  another assignment, or when the role is not valid that day — see
  [shifts](../operations/staff/shifts.md#shift_assignments)
- **Correct what happened**: a past assignment can be marked late, left early or did not come, and
  takes actual times — the plan is the fact unless corrected
- **Copy the previous week**: one action copies last week's assignments into this one. Days of absence
  and roles no longer valid are skipped, and what was skipped is shown. Managers of coffee shops
  arrange a week this way; without it every week is filled in from nothing
- **Amounts** — each assignment's cost and the day's total — only with `payroll.view`
- **Past weeks can be edited**, since there is no month close; every change is in the
  [audit log](../operations/access/audit.md)
