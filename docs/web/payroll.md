---
title: Payroll
type: page
tags: [crew_system, web, ui, payroll, report, export]
sources: []
related: [_index.md, staff.md, calendar.md, ../operations/staff/pay.md, ../operations/economics/profit.md, ../operations/staff/absence.md]
updated: 2026-12-13
stable: false
---

# Payroll

Screens 10 and 11 of the [web](_index.md): the month's payroll and an employee's calculation. How the
figures are calculated is in [pay](../operations/staff/pay.md). Decided 2026-12-13.

## The month's payroll

`/orgs/{org_id}/payroll?month=2026-11` — `payroll.view`. A month is chosen at the top.

### The organisation's view

`payroll.view` on the organisation:

- **Totals**: the organisation's payroll, the points' labour, the shared costs
- **By point**:

  | Point | Shifts | Salaries | Absences | Labour of the point | Working days | Share of shared costs | After distribution |
  |---|---|---|---|---|---|---|---|

  The rule — by working days — is named under the table — see
  [profit](../operations/economics/profit.md#shared-costs-are-distributed-by-working-days)
- **By employee**: name, salaries, shifts, absences, total; a row opens the employee's calculation
- **Warnings**: sick leave waiting for an amount; vacation amounts differing from their calculation
- **Export to CSV** of the table by employee. Pay is made by an accountant outside the product, and
  without an export the figures would be copied by hand

### A point's view

`payroll.view` on a point only: the labour of that point alone, and the employees part of whose pay is
charged to it — that part only. No shared costs and no organisation totals.

## An employee's calculation

`/orgs/{org_id}/staff/{employee_id}/payroll?month=` — `payroll.view`; and as **My pay**,
`/orgs/{org_id}/me/payroll?month=`, for every employee with no right.

Every line with its formula and the point it is charged to:

```
Manager, salary    1500 × 16/20       = 1200.00   → point A
Barista, shifts    10 h × 8.00        =   80.00   → point A
Barista, shifts     6 h × 8.00        =   48.00   → point B
Sick leave         120.00             →  A 90.00, B 30.00
```

The total is the sum of the rounded lines — see [pay](../operations/staff/pay.md#rounding).
