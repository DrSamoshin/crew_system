---
title: Pay
type: page
tags: [crew_system, operations, staff, payroll, cost-attribution]
sources: []
related: [pay-taxes.md, _index.md, ../access/memberships.md, ../access/employees.md, ../access/rights-and-roles.md, shifts.md, timesheet.md, absence.md, absences.md, calendar.md, ../economics/profit.md, ../organisation/income-and-costs.md, ../access/visibility.md, ../_todo.md, ../../first-feature.md, ../economics/costs.md, ../../web/payroll.md, ../../web/staff.md]
updated: 2026-12-26
stable: false
---

# Pay

**Labour is counted at the organisation and charged to points.** Every employee has a monthly
payroll made of three parts; the organisation's payroll is the sum of its employees'. How much of it
a point carries is decided by how each part is tied to a point. Decided 2026-12-02.

## Pay belongs to roles

An [employee](../access/employees.md) is paid according to the roles they hold — **a role is also a
position**, decided 2026-12-03, see [memberships](../access/memberships.md#roles). The role carries
default pay; the employee's role carries their own.

**An employee's role carries one form of pay: a salary, an hourly rate, a rate per shift, or none**,
and an employee may hold several roles, several at one point among them. A manager on a salary who
also works as a barista holds a second role, a Barista with an hourly rate or a rate per shift: one
role, one way of paying, so every line of a calculation reads as one role and one form of pay.
Decided 2026-12-17; the rate per shift added 2026-12-20

**Every working day is a shift, whatever the pay.** When and where anybody works — on a salary, by
the hour, by the shift or unpaid — is a [shift assignment](shifts.md#shift_assignments) under one of
their roles, arranged in the schedule; the form of pay decides only what a shift is worth. There is
no weekly schedule of a salary: a salary works shifts like everybody else, two days on and two off as
easily as Monday to Friday. Decided 2026-12-20

**Giving a role and setting pay are different rights.** `staff.edit` gives a role at its default pay;
a personal salary or rate, and every change of pay, needs `payroll.edit` — see
[rights-and-roles](../access/rights-and-roles.md#features-of-the-first-release).

Pay is calculated by the system rather than entered as a finished figure, because an employee can see
their own calculation and it therefore has to be explainable. The one figure entered by hand is the
amount of an absence, and even there the system's suggestion is kept beside it — see
[absence](absence.md).

## An employee's payroll for a month

| Part | Calculated as | Charged to |
|---|---|---|
| **Salary** | Salary × (calendar days in the role's period − absence days in it) / calendar days of the month, for each row of a salaried role — see [below](#part-of-a-month) | The points of the role's shifts that month, in proportion to their number, `missed` ones left out; with no such shift, the points the role is held at, equally; an organisation role with no shift makes it a shared cost — see [below](#where-a-salary-is-charged) |
| **Hourly shifts** | Hourly rate × hours of each shift assignment | The point of the shift |
| **Shifts at a rate per shift** | The rate for each shift assignment that is not `missed`, whatever its hours | The point of the shift |
| **Absences** | The amount of each absence, split by its days across months | The points in proportion to what the employee earned at each over the averaging period — see [absence](absence.md#which-point-carries-it) |

- **A salary is fixed per month.** It does not depend on how many shifts the month has or whether
  they were worked: a `missed` shift takes nothing from it; only an absence does, by its calendar
  days — see [absence](absence.md#an-absence-reduces-every-salary). Decided 2026-12-20
- **A shift under a role with no pay costs nothing**: it shows who works when, and adds no line
- **What reaches a point is labour of that point** and part of its profit before distribution.
  **What reaches no point is a shared cost** of the organisation, distributed by working days in the
  estimate after distribution — see [profit](../economics/profit.md)
- **The organisation's payroll** — the sum over every employee — is what its net profit carries as
  labour, whichever point each part was charged to

## An example

A 30-day month. Anna holds three roles, all of them point roles:

- Manager — salary 1500, at points A and B; her manager shifts that month: 12 at A, 6 at B
- Barista — hourly 8.00, at points A and B; 10 hours of shifts at A and 6 at B
- Runner — 20.00 per shift, at point B; 3 shifts, one of them `missed`

She is on sick leave for 6 days, with an amount of 120. Over the averaging period three quarters of
her earnings were at A. The organisation also has an accountant on a salary of 1200 in an
organisation role with no shifts, and three points working the whole month.

| | Point A | Point B | Point C | Shared |
|---|---|---|---|---|
| Anna, manager: 1500 × 24/30 = 1200, by shifts 12 : 6 | 800.00 | 400.00 | — | — |
| Anna, barista shifts: 128 | 80.00 | 48.00 | — | — |
| Anna, runner: 2 shifts × 20.00 | — | 40.00 | — | — |
| Anna, sick leave: 120 | 90.00 | 30.00 | — | — |
| **Labour of the point** | **970.00** | **518.00** | **0** | |
| Accountant: 1200 | | | | 1200.00 |
| Shared, distributed by working days | 400.00 | 400.00 | 400.00 | |

Anna's payroll is 1488; the organisation's is 2688.

## Part of a month

**Each row of an employee's role is calculated on its own, by calendar days.** Decided 2026-12-13;
calendar days in place of the days of a weekly schedule since 2026-12-20, when salaries moved onto
shifts:

```
salary × (calendar days inside the row's period − absence days inside it)
       / calendar days of the month
```

The numerator counts the days the row is valid; the denominator counts the month as if it were
valid throughout. A hire, a departure or a raise in the middle of a month then splits the month
exactly, and no change has to wait for the first of a month. Calendar days keep the calculation
apart from the schedule: a salary does not change with how the shifts were arranged, an absence that
clears shifts still takes its share, and an employee can check the figure by hand.

A month of 30 days:

| Case | Calculation | Salary |
|---|---|---|
| Hired on the 16th, 15 days left | 1500 × 15/30 | 750 |
| Raised from 1500 to 1800 from the 16th, 15 days on each row | 1500 × 15/30 + 1800 × 15/30 | 1650 |
| Hired on the 16th, 3 of those 15 days on sick leave | 1500 × 12/30 | 600 |

## Where a salary is charged

**A salary follows the shifts worked under it.** Its amount for the month is divided between the
points of the role's shifts in that month in proportion to their number, leaving out `missed` ones —
a shift missed did not hold the person at the point. With no such shift — a month of vacation, a
schedule not arranged — the amount is divided equally between the points the role is held at, and an
organisation role with no shift makes it a shared cost. The division keeps every cent, as below.
Decided 2026-12-20.

A salary of 1200 with 10 shifts at Gedimino 12 and 5 at Pilies 4, one of those 5 `missed`: 10 : 4,
857.14 and 342.86.

**Each row of the role is divided on its own**, like its amount: by the role's shifts dated within
that row's period, and with none, equally between that row's own points. A manager at point A from
the 1st to the 15th and moved to point B from the 16th, with 6 shifts at A before and 6 at B after,
charges the first row wholly to A and the second wholly to B — a point is never charged for a period
the row did not reach it. Decided 2026-12-20.

## Rounding

Decided 2026-12-13.

- **Calculated exactly, rounded only where a figure is shown or stored.** Everything in between is
  exact decimal arithmetic — see [architecture](../../architecture.md#backend)
- **Each line of an employee's monthly calculation is rounded to cents**: a salary for each row of a
  role, shifts for the month at each point, each absence's share of the month. **The total is the
  sum of the rounded lines**, so a calculation an employee reads always adds up to the cent
- **A stored amount is rounded when it is stored** — an absence's amount, `NUMERIC(10,2)`
- **Half-up**: 0.005 becomes 0.01. It is what an accountant or a calculator does, so a figure can be
  checked by hand
- **Dividing a sum keeps every cent — the largest remainder.** Every share is rounded down, and the
  cents still missing go one by one to the shares with the largest remainder dropped; on a tie, to
  the point created first, or the earlier month when an absence is divided across months (decided
  2026-12-15). A salary of 1000 over three points is 333.34, 333.33 and 333.33. Shares always add up
  to what was divided, so the points' figures add up to the organisation's — apart from a month in
  which no point has a working day, whose shared costs stay on the organisation, see
  [profit](../economics/profit.md#shared-costs-are-distributed-by-working-days)

## Taxes on top

**Every figure on this page is what the employee takes home.** What the organisation pays with taxes is
calculated from it by the organisation's list of rates, and that total is what a point carries — see
[taxes on pay](pay-taxes.md). Decided 2026-12-26.

## Not modelled

**A share of revenue and tips are deliberately left for later** — decided 2026-09-20. A bonus budget
kept at the organisation is planned and is settled with the economics block — see
[_todo.md](../_todo.md).

## What an employee sees

Their own [calendar](calendar.md) and their own pay calculation, and nothing else about money. See
[visibility](../access/visibility.md).
