---
title: Payroll
type: page
tags: [crew_system, web, ui, payroll, report, export]
sources: []
related: [../operations/staff/pay-taxes.md, _index.md, staff.md, schedule.md, calendar.md, ../operations/staff/pay.md, ../operations/economics/profit.md, ../operations/staff/absence.md, design.md, design/screens/organisation/_index.md, design/screens/states/_index.md, design/screens/economics/_index.md, design/screens/mine/_index.md, costs.md, economics.md]
updated: 2026-12-30
stable: false
---

# Payroll

Screens 10 and 11 of the [web](_index.md): the month's payroll — the Payroll tab of the Economics
section — and an employee's calculation. How the
figures are calculated is in [pay](../operations/staff/pay.md). Decided 2026-12-13.

## The month's payroll

`/orgs/{org_id}/payroll?month=2026-11` — `payroll.view`. A month is chosen at the top, as [any
period](design.md#choosing-a-period); so it is on an employee's calculation and My pay.

### The organisation's view

`payroll.view` on the organisation:

- **Totals**: the organisation's payroll, the points' labour, the shared costs
- **By point**:

  | Point | Shifts | Salaries | Absences | Labour of the point | Opening hours | Share of shared costs | After distribution |
  |---|---|---|---|---|---|---|---|

  The rule — by the [opening hours](../operations/economics/point-economics.md#common-costs-go-by-working-hours) of each point in the month, by working days until the economics of a month is built — is named under the table — see
  [profit](../operations/economics/profit.md#shared-costs-are-distributed-by-working-days)
- **By employee**: name, salaries, shifts, absences, total; a row opens the employee's calculation
- **Warnings**: sick leave waiting for an amount; vacation amounts differing from their calculation
- **Export to CSV** of the table by employee. Pay is made by an accountant outside the product, and
  without an export the figures would be copied by hand
  - **The file is in English whatever the interface language**: fixed English column names,
    numbers with a dot as the decimal separator and no thousands separator, dates as `YYYY-MM-DD`.
    It is a file for an accounting program, not a page, so the server writes it and holds no
    language for it. Decided 2026-12-19 — see [languages](languages.md#what-is-translated)

### With taxes

While the month has a list of [taxes on pay](../operations/staff/pay-taxes.md) — decided
2026-12-26:

- **Totals**: take-home, taxes and the total with taxes come first; the points' labour and the shared
  costs are with taxes
- **By point**: Taxes stand between Absences and Labour of the point, which includes them, as the share of
  shared costs does
- **By employee**: take-home in place of the total, a column for each tax by its name, and the total
  with taxes. On a phone a card shows take-home, taxes in one sum and the total
- **The CSV** gets `withheld`, `before_taxes`, `on_top` and `total_with_taxes` after its columns
- **A line under the tables** says that the taxes are calculated at the organisation's average rates

A month with no list looks as it does above, with none of this.

### A point's view

`payroll.view` on a point only: the labour of that point alone, and the employees part of whose pay is
charged to it — that part only. No shared costs and no organisation totals.

## An employee's calculation

`/orgs/{org_id}/staff/{employee_id}/payroll?month=` — `payroll.view`; and as **My pay**,
`/orgs/{org_id}/me/payroll?month=`, for every employee with no right.

Every line with its formula and the point it is charged to:

```
Manager, salary    1500 × 24/30 days  = 1200.00   → by shifts 12 : 6, A 800.00, B 400.00
Barista, shifts    10 h × 8.00        =   80.00   → point A
Barista, shifts     6 h × 8.00        =   48.00   → point B
Runner, shifts     2 × 20.00          =   40.00   → point B
Sick leave         120.00             →  A 90.00, B 30.00
```

The total is the sum of the rounded lines — see [pay](../operations/staff/pay.md#rounding).

**Under the total stand the taxes**, while the month has a list, in the manager's view and in My pay
alike — decided 2026-12-26:

```
Take-home                              1488.00
Income tax            13%               224.93
Social fund           1% + 34%          605.58
Accident insurance    0.6%               10.38
Total with taxes                       2328.89
```

With a note: calculated at the organisation's average rates, a payslip may differ. A point-level reader
sees the point's part of each tax, as of the pay, and the rates without the whole amounts.

- **A point-level reader sees only that point's part**, as in [a point's view](#a-points-view):
  with `payroll.view` at point A alone, the calculation shows the lines charged to A and A's share of
  a divided line — "Sick leave → A 90.00" — and a total of A's part only, with a note that the
  employee has pay charged elsewhere, without amounts. The whole calculation is seen with
  `org.payroll.view`, and by the employee in My pay. Decided 2026-12-15. **A divided line shows only
  the point's share** — no whole formula and no whole amount, which would tell the employee's pay
  beyond the point; the mock-up's formula is illustration. Confirmed 2026-12-19
- **A point-level reader opens only an employee with pay charged to that point** in the month — the
  same employees as [a point's view](#a-points-view). An employee in an organisation role with no
  shifts that month, whose salary is wholly a shared cost, is not found at point level, even though
  the role reaches every point. Decided 2026-12-15
- **A salary line shows how it was divided**: by the role's shifts at each point that month, or
  by the opening hours of its points when it had none — see [pay](../operations/staff/pay.md#where-a-salary-is-charged).
  Decided 2026-12-20

## Mock-ups

How they look — read with [design](design.md). Behaviour stays as described above.

- [economics payroll by employee phone](design/screens/economics/economics-payroll-by-employee-phone.png)
- [economics payroll by point phone](design/screens/economics/economics-payroll-by-point-phone.png)
- [economics payroll desktop](design/screens/economics/economics-payroll-desktop.png)
- [economics payroll with taxes desktop](design/screens/economics/economics-payroll-with-taxes-desktop.png)
- [economics payroll with taxes phone](design/screens/economics/economics-payroll-with-taxes-phone.png)
- [employee calculation organisation reader desktop](design/screens/economics/employee-calculation-organisation-reader-desktop.png)
- [employee calculation point reader gedimino 12 only phone](design/screens/economics/employee-calculation-point-reader-gedimino-12-only-phone.png)
- [mine my pay desktop](design/screens/mine/mine-my-pay-desktop.png)
- [mine my pay phone](design/screens/mine/mine-my-pay-phone.png)
- [mine my pay with taxes desktop](design/screens/mine/mine-my-pay-with-taxes-desktop.png)
- [mine my pay with taxes phone](design/screens/mine/mine-my-pay-with-taxes-phone.png)
