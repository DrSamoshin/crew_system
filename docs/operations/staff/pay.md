---
title: Pay
type: page
tags: [crew_system, operations, staff, payroll, cost-attribution]
sources: []
related: [_index.md, ../access/memberships.md, ../access/employees.md, ../access/rights-and-roles.md, shifts.md, timesheet.md, absence.md, absences.md, calendar.md, ../economics/profit.md, ../organisation/income-and-costs.md, ../access/visibility.md, ../_todo.md, ../../first-feature.md, ../economics/costs.md, ../../web/payroll.md, ../../web/staff.md]
updated: 2026-12-17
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

**An employee's role carries a salary, an hourly rate, or neither — never both,** and an employee
may hold several roles, several at one point among them. A manager on a salary who also works shifts
holds a second role with an hourly rate, a Barista for instance: one role, one way of paying, so every
line of a calculation reads as one role and one form of pay. Decided 2026-12-17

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
| **Salary** | Salary × (schedule days in the role's period − absence days on them) / schedule days of the whole month, for each row of a salaried role — see [below](#part-of-a-month) | The points the role is held at, equally; an organisation role makes it a shared cost |
| **Shifts** | Hourly rate × hours of each shift assignment | The point of the shift |
| **Absences** | The amount of each absence, split by its days across months | The points in proportion to what the employee earned at each over the averaging period — see [absence](absence.md#which-point-carries-it) |

- **A salary is fixed per month.** It does not depend on how many schedule days the month has; the
  schedule only decides what an absence takes away — see [absence](absence.md#an-absence-reduces-every-salary)
- **What reaches a point is labour of that point** and part of its profit before distribution.
  **What reaches no point is a shared cost** of the organisation, distributed by working days in the
  estimate after distribution — see [profit](../economics/profit.md)
- **The organisation's payroll** — the sum over every employee — is what its net profit carries as
  labour, whichever point each part was charged to

## An example

A month in which Anna's salary schedules give 20 weekdays and 4 Mondays. Anna holds three roles, all
of them point roles:

- Manager — salary 1500, Monday to Friday, at point A
- Buyer — salary 500, Mondays, at points A and B
- Barista — hourly 8.00, at points A and B

She works 10 hours of shifts at A and 6 at B, and is on sick leave from Monday to Thursday of one
week, with an amount of 120. Over the averaging period three quarters of her earnings were at A.
The organisation also has an accountant on a salary of 1200 in an organisation role, and three points
working the whole month.

| | Point A | Point B | Point C | Shared |
|---|---|---|---|---|
| Anna, manager: 1500 × 16/20 = 1200 | 1200.00 | — | — | — |
| Anna, buyer: 500 × 3/4 = 375 | 187.50 | 187.50 | — | — |
| Anna, barista shifts: 128 | 80.00 | 48.00 | — | — |
| Anna, sick leave: 120 | 90.00 | 30.00 | — | — |
| **Labour of the point** | **1557.50** | **265.50** | **0** | |
| Accountant: 1200 | | | | 1200.00 |
| Shared, distributed by working days | 400.00 | 400.00 | 400.00 | |

Anna's payroll is 1823; the organisation's is 3023.

## Part of a month

**Each row of an employee's role is calculated on its own.** Decided 2026-12-13:

```
salary × (schedule days inside the row's period − absence days on them)
       / schedule days of the whole month, by that row's schedule
```

The numerator counts the days the row is valid; the denominator counts the month as if it were
valid throughout. A hire, a departure or a raise in the middle of a month then splits the month
exactly, and no change has to wait for the first of a month.

A schedule of Monday to Friday, 20 such days in the month:

| Case | Calculation | Salary |
|---|---|---|
| Hired on the 15th, 10 schedule days left | 1500 × 10/20 | 750 |
| Raised from 1500 to 1800 from the 16th, 10 days on each row | 1500 × 10/20 + 1800 × 10/20 | 1650 |
| Hired on the 15th, 2 of those 10 days on sick leave | 1500 × 8/20 | 600 |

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

## Not modelled

**A share of revenue and tips are deliberately left for later** — decided 2026-09-20. A bonus budget
kept at the organisation is planned and is settled with the economics block — see
[_todo.md](../_todo.md).

## What an employee sees

Their own [calendar](calendar.md) and their own pay calculation, and nothing else about money. See
[visibility](../access/visibility.md).
