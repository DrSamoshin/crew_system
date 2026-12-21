---
title: A Point's Schedule
type: page
tags: [crew_system, web, ui, schedule, shifts]
sources: []
related: [_index.md, staff.md, calendar.md, ../operations/staff/timesheet.md, ../operations/staff/shifts.md, ../operations/points/points.md, ../operations/staff/absence.md, design.md, design/screens/organisation/_index.md, design/screens/states/_index.md, design/screens/schedule/_index.md]
updated: 2026-12-21
stable: false
---

# A Point's Schedule

Screen 8 of the [web](_index.md): `/orgs/{org_id}/points/{point_id}/schedule`. `shifts.view` to see,
`shifts.edit` to change; amounts need `payroll.view`. Decided 2026-12-13.

**The point** is chosen among those where the person holds `shifts`; with one point there is no
choice. The menu opens `/orgs/{org_id}/schedule`, which asks for the point or goes straight to the
only one — see [addresses](_index.md#addresses).

- **Every point where the person holds `shifts` is offered**, whether the right comes from a role at
  the point or from an organisation role — no `points.view` needed. Each card shows the point's
  name, today's hours and how many people are on shift today; a point not yet open shows its opening
  date instead ("Opens 5 Jan 2027 · no shifts yet"). The timezone is not shown, as in the list of
  points. Decided 2026-12-15, the card 2026-12-19
- **Times are on the point's clock**: the week, its days, the hours, the spans and every assignment
  are in the point's [timezone](../operations/points/points.md), never the browser's, so a manager in
  another zone sees what the staff see. Decided 2026-12-15

## A week as a grid

- **Columns are the seven days.** Above each, the point's hours in force that day and, once a shift
  exists, its span — see [timesheet](../operations/staff/timesheet.md). A day the hours mark as closed
  is shaded but can still be assigned: hours only suggest a time, they forbid nothing
- **Rows are the employees who can work at the point**: everybody holding a valid role at this point
  or an organisation role, whatever its pay — a salary, an hourly rate, a rate per shift or none.
  Decided 2026-12-20
- **A cell** holds the assignment or assignments — time and role. An absence fills the cell and
  blocks it — one block across its days, with its kind ("Paid vacation", "Sick leave") only for a
  reader with `absences.view`, and "Absent" for anybody else: whoever arranges shifts need not learn
  of a sick leave (2026-12-19); an event that day is marked. The week the server answers carries each employee's events
  of the week, so the grid needs no other request. Decided 2026-12-19

## Actions

- **Assign**: tapping a cell fills in the time from the point's hours for that day and the role: the
  one role when there is one; with several, the role of the employee's last assignment at this point
  before that day, if that role is valid that day and reaches the point — see
  [timesheet](../operations/staff/timesheet.md#an-assignment-names-a-role) — or none to be chosen. Each role in the choice shows its form of pay — "Manager · salary",
  "Barista · €45 per shift". All editable. It is refused — with the reason — on a day of absence, when
  it overlaps another assignment of the employee at any point, or when the role is not valid that day
  (decided 2026-12-20) — see
  [shifts](../operations/staff/shifts.md#shift_assignments)
- **Where "+ Assign" shows.** On the desktop grid an empty cell shows "+ Assign" only while the
  pointer is over it or it has keyboard focus, so a week stays readable and the grid works without a
  mouse; a cell with only an event is empty. On a phone, with no hover, "+ Assign" always shows under
  every employee with no shift on the chosen day. Decided 2026-12-21
- **A week with no shifts** shows an empty state with "+ Assign": it opens the same assigning dialog
  with the employee and the day chosen in it, since there is no cell to start from. Decided
  2026-12-19
- **Change or remove a future shift**, until its planned start, to a start still in the future: new times are saved in one step and
  refused with the reason as assigning is — see
  [shifts](../operations/staff/shifts.md#shift_assignments). Decided 2026-12-19
- **Record what happened**, on the day of the shift or later — see
  [shifts](../operations/staff/shifts.md#shift_assignments):
  - **Late** and **Left early** — asks for the actual time; both can be marked on one assignment
  - **Did not come** — the assignment becomes `missed`: zero hours, the plan kept
  - **Change the time** with no mark — a change by agreement, no fault recorded
  - Marked assignments are visible in the grid
- **No copying and no recurring shifts** for now: every assignment is arranged on its own; either is
  added when it is needed
- **Amounts** — each assignment's cost and the day's total — only with `payroll.view`. With it the
  week also carries the pay of each employee's roles in force: it is shown under the name, and
  assigning previews what the shift is worth by the chosen role — "8 h × €8.00 = €64.00" by the
  hour, "€45.00 per shift", "In the salary" for a salary, "No pay" for a role without pay. A salary
  and no pay add nothing to the day's total. Without the right the week carries no pay. Decided
  2026-12-19; every form of pay 2026-12-20
- **Past weeks can be edited**, since there is no month close; every change is in the
  [audit log](../operations/access/audit.md)

## Mock-ups

How they look — read with [design](design.md). Behaviour stays as described above.

- [schedule a future shift change or remove phone](design/screens/schedule/schedule-a-future-shift-change-or-remove-phone.png)
- [schedule assign a shift desktop](design/screens/schedule/schedule-assign-a-shift-desktop.png)
- [schedule assign a shift refused phone](design/screens/schedule/schedule-assign-a-shift-refused-phone.png)
- [schedule choose a point desktop](design/screens/schedule/schedule-choose-a-point-desktop.png)
- [schedule point day phone](design/screens/schedule/schedule-point-day-phone.png)
- [schedule point week desktop](design/screens/schedule/schedule-point-week-desktop.png)
- [schedule record what happened desktop](design/screens/schedule/schedule-record-what-happened-desktop.png)
- [empty a week with no shifts phone](design/screens/states/empty-a-week-with-no-shifts-phone.png)
