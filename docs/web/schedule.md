---
title: Schedule
type: page
tags: [crew_system, web, ui, schedule, shifts]
sources: []
related: [_index.md, staff.md, calendar.md, payroll.md, ../operations/staff/timesheet.md, ../operations/staff/shifts.md, ../operations/points/points.md, ../operations/staff/absence.md, design.md, design/screens/organisation/_index.md, design/screens/states/_index.md, design/screens/schedule/_index.md, catalogue.md]
updated: 2026-12-30
stable: false
---

# Schedule

Screen 8 of the [web](_index.md): `/orgs/{org_id}/schedule` for all points and
`/orgs/{org_id}/points/{point_id}/schedule` for one. `shifts.view` to see,
`shifts.edit` to change; pay needs `payroll.view`. Decided 2026-12-13.

**The menu opens all points.** `/orgs/{org_id}/schedule` shows the week of every point where the
person holds `shifts`, [in one list of employees](#all-points). The choice at the top of the screen
offers "All points" first and then each point, which opens at its own address; with one point there
is no "All points" and the menu goes straight to it — see [addresses](_index.md#addresses). Decided
2026-12-25, replacing the screen with a card for each point

- **Every point where the person holds `shifts` is offered**, whether the right comes from a role at
  the point or from an organisation role — no `points.view` needed. Decided 2026-12-15
- **Times are on the point's clock**: the week, its days, the hours, the spans and every assignment
  are in the point's [timezone](../operations/points/points.md), never the browser's, so a manager in
  another zone sees what the staff see. Decided 2026-12-15

**The week is chosen** with the arrows or from a calendar — see [choosing a period](design.md#choosing-a-period). Decided 2026-12-30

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
- **The days stay in view while the employees scroll.** On the desktop the list of employees scrolls
  inside the grid; the row with the days, their hours and spans stays pinned above it, with the
  title, the point and the week. On a phone the strip of days stays pinned at the top and the rest
  scrolls under it. Decided 2026-12-25
- **The names and today stand out quietly**, on the grid of one point and of all points. Decided 2026-12-25:
  - **The column of employees** has the `bg/subtle` background and a 2 px `border/control` line on its
    right, and stays in place when the grid is scrolled sideways, as the days do when it is scrolled
    down
  - **Today** is tinted from top to bottom: `accent/subtle` in the row of days, `accent/today` below it;
    its shifts are on `bg/canvas`, so they do not melt into the tint. Absences, missed shifts and
    events keep their colours
  - **Today on a closed day** stays shaded as closed below, and only its cell in the row of days is
    tinted
  - **On a phone** today's name and number in the strip are in `accent/text` while another day is chosen

## All points

The same week, with the shifts of all the offered points together. What is not named here works as on
one point. Decided 2026-12-25

- **One row for an employee**: everybody holding a valid role at any of these points or an
  organisation role, once, however many points they work at
- **A shift names its point**: time, role and point. Only the shifts of the offered points are shown —
  a shift at a point where the reader holds no `shifts` is not, though it still refuses one that
  overlaps it
- **Each shift is on its own point's clock**, and falls on the day it has there
- **Events and "Today" are on the reader's own clock**, the browser's: an event belongs to no point, and
  the organisation has no timezone. An event falls on the day it has on that clock. On one point
  both stay on the point's clock. The subtitle stays "Times on each point's clock"
- **The days carry no hours and no span, and none is shaded as closed**: every point has its own
- **Assign chooses the point first.** The dialog has a point before the role: only points where the
  person holds `shifts.edit` and that a role of the employee valid that day reaches. The only one is
  filled in; with several, the point of the employee's last assignment before that day among them, or
  none to be chosen. The time comes from the hours of the chosen point and the role from the rule for
  one point; both follow when the point is changed. "+ Assign" does not show where no point is left
  to offer
- **A shift is changed and recorded** only with `shifts.edit` at its point
- **On a phone** the chosen day holds the same list, each shift with its point

## One role

A choice of role stands beside the choice of point, "All roles" first — in the schedule of all points
and of one, on a phone too. Decided 2026-12-25

- **It offers the roles the employees of the week shown hold there**, one at a time
- **Only the employees who hold the chosen role stay**, with all their shifts: a shift under another
  role is shown paler, not hidden, so nobody looks free on a day they work. Absences and events stay
  as they are
- **Assigning fills in the chosen role** when the employee holds it at the point on that day; otherwise
  the role is filled in as usual
- **The choice stays** when the week or the point is changed, and is in the address (`?role=`), so a
  link opens the same view. When nobody holds the role in the new week or at the new point, the
  schedule says so and offers "All roles"

## Actions

- **Assign**: tapping a cell fills in the time from the point's hours for that day and the role: the
  one role when there is one; with several, the role of the employee's last assignment at this point
  before that day, if that role is valid that day and reaches the point — see
  [timesheet](../operations/staff/timesheet.md#an-assignment-names-a-role) — or none to be chosen. Each role in the choice shows its form of pay — "Manager · salary",
  "Barista · €45 per shift". All editable. It is refused — with the reason — on a day of absence, when
  it overlaps another assignment of the employee at any point, or when the role is not valid that day
  (decided 2026-12-20) — see
  [shifts](../operations/staff/shifts.md#shift_assignments)
- **Where "+ Assign" shows.** On the desktop grid a cell shows "+ Assign" only while the pointer is
  over it or it has keyboard focus, so a week stays readable and the grid works without a mouse. On
  a phone, with no hover, it always shows under every employee of the chosen day. Both hold for a
  day that already has a shift, below it: an employee may have two shifts a day that do not overlap.
  A day of absence has none. Decided 2026-12-21, a day with a shift 2026-12-25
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
- **The schedule shows no cost of shifts** — neither an amount on a shift nor a day's total, on the
  desktop grid and on a phone, whatever the reader's rights: the schedule is about who works when.
  What shifts cost is in the [payroll](payroll.md). Decided 2026-12-25, replacing the amounts of
  2026-12-19
- **Pay when arranging a shift** — only with `payroll.view`. With it the week carries the pay of each
  employee's roles in force: it is shown under the name, and the dialogs that assign, change or
  record a shift preview what it is worth by its role — "8 h × €8.00 = €64.00" by the hour,
  "€45.00 per shift", "In the salary" for a salary, "No pay" for a role without pay. Without the
  right the week carries no pay. Decided 2026-12-19; every form of pay 2026-12-20
- **Past weeks can be edited**, since there is no month close; every change is in the
  [audit log](../operations/access/audit.md)

## Mock-ups

How they look — read with [design](design.md). Behaviour stays as described above.

- [schedule a future shift change or remove phone](design/screens/schedule/schedule-a-future-shift-change-or-remove-phone.png)
- [schedule all points day phone](design/screens/schedule/schedule-all-points-day-phone.png)
- [schedule all points one role desktop](design/screens/schedule/schedule-all-points-one-role-desktop.png)
- [schedule all points one role phone](design/screens/schedule/schedule-all-points-one-role-phone.png)
- [schedule all points week desktop](design/screens/schedule/schedule-all-points-week-desktop.png)
- [schedule assign a shift all points desktop](design/screens/schedule/schedule-assign-a-shift-all-points-desktop.png)
- [schedule assign a shift desktop](design/screens/schedule/schedule-assign-a-shift-desktop.png)
- [schedule assign a shift refused phone](design/screens/schedule/schedule-assign-a-shift-refused-phone.png)
- [schedule choose a week desktop](design/screens/schedule/schedule-choose-a-week-desktop.png)
- [schedule choose a week months desktop](design/screens/schedule/schedule-choose-a-week-months-desktop.png)
- [schedule choose a week months phone](design/screens/schedule/schedule-choose-a-week-months-phone.png)
- [schedule choose a week phone](design/screens/schedule/schedule-choose-a-week-phone.png)
- [schedule point day phone](design/screens/schedule/schedule-point-day-phone.png)
- [schedule point week desktop](design/screens/schedule/schedule-point-week-desktop.png)
- [schedule record what happened desktop](design/screens/schedule/schedule-record-what-happened-desktop.png)
- [empty a week with no shifts phone](design/screens/states/empty-a-week-with-no-shifts-phone.png)
