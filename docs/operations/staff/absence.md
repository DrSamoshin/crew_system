---
title: Absence
type: page
tags: [crew_system, operations, staff, absence, vacation, sick-leave, payroll]
sources: []
related: [pay-taxes.md, _index.md, absences.md, pay.md, ../access/memberships.md, shifts.md, timesheet.md, calendar.md, ../economics/profit.md, ../economics/periods.md, ../organisation/organisations.md, ../access/rights-and-roles.md, ../_todo.md, events.md, ../../first-feature.md, ../../configuration.md, ../../web/calendar.md, ../../web/payroll.md, ../../web/schedule.md, ../access/visibility.md]
updated: 2026-12-26
stable: false
---

# Absence

Days an employee is away from work: paid vacation, unpaid vacation and sick leave. An absence blocks
shifts, reduces salaries and, when it is paid, is a labour cost of its own. Decided 2026-12-02.

## Three kinds

| Kind | Amount | Uses the vacation balance |
|---|---|---|
| **Paid vacation** | Suggested by the system from average earnings, editable | Yes |
| **Unpaid vacation** | Always zero | No |
| **Sick leave** | Entered by hand, with `payroll.edit` | No |

The kind is chosen when the absence is created in an employee's [calendar](calendar.md). Every kind
blocks shifts and reduces salaries in the same way; they differ only in money and in the balance.

**An absence belongs to an employee in an organisation**, not to one of their roles. An employee
holding several roles is away from all of them at once.

**Dates and money are different rights.** Decided 2026-12-13, by the same rule as giving a role and
setting pay — see [rights-and-roles](../access/rights-and-roles.md#features-of-the-first-release).

- **`org.absences.edit` records the kind and the dates.** From that moment shifts are blocked and
  salaries reduced. A paid vacation is saved with the system's suggestion, an unpaid one with zero,
  a sick leave **with no amount yet**, waiting for one
- **`payroll.edit` decides the money**: enters a sick leave's amount and changes a paid vacation's
  suggestion
- **Without `payroll.view` no amount is shown.** A manager sees the absence in the calendar, not what
  it costs

An employee does not request their own absence in the system.

Days are calendar days, from the first to the last inclusive. Absences of one employee do not
overlap.

## An absence blocks shifts

**Nobody is assigned to a shift on a day of their absence.** The check runs both ways:

- A `scheduled` assignment whose shift date falls inside an absence of that employee is refused
- An absence covering days on which the employee has a `scheduled` assignment is refused, naming
  those assignments, unless the manager clears them in the same action. **Clearing follows one
  rule**: an assignment whose planned start has passed in the point's timezone — the one in progress
  and any earlier one — becomes `missed`; one not yet started is deleted. The absence and every
  change to its assignments are one transaction, each assignment recorded in the audit log, so a
  shift never loses an employee without anybody deciding it. Clearing needs `shifts.edit` at the
  point of every assignment; without it the absence is refused as before. Decided 2026-12-18
- **A `missed` assignment does not block an absence.** The usual reason for not coming is illness: the
  manager marks the shift `missed`, then records the sick leave over that day, and both stay — who was
  expected, and why they were not there. On a day of absence an assignment can only be `missed`.
  Decided 2026-12-13

## An absence reduces every salary

A salary is a fixed sum per month. For each salaried role separately, by calendar days — see
[pay](pay.md#part-of-a-month):

```
salary × (calendar days in the role's period − absence days in it) / calendar days of the month
```

Every absence day takes its share, whether or not a shift stood on it: the shifts are cleared by the
absence, and a salary does not depend on them. Calendar days since 2026-12-20, when salaries moved
onto shifts; before, the days of a weekly schedule. The reduction applies to all three kinds: on paid
vacation the employee is paid the vacation amount instead of the salary, not on top of it.

## The vacation balance

**An organisation has a norm** — vacation days per year, with a period of its own in
[vacation_norms](../organisation/organisations.md#vacation_norms). The balance of an employee in that
organisation:

```
balance on day D:
  accrued = Σ over each day up to D holding any valid role in the organisation:
            norm in force that day / 365
  used    = days of paid vacation that started before D
  balance = accrued − used
```

**D depends on what is asked.** Decided 2026-12-13:

- **The calendar header** shows the balance on today
- **Adding a paid vacation** checks the balance on its first day: everything accrued until then, less
  the paid vacations before it. A summer vacation planned in spring sees the days that accrue by
  summer. The warning names the day: "by 1 March 16 days accrued; 2 left after this vacation"

- **A change of the norm counts from its date.** Days before it accrue at the old norm, days after it
  at the new one, so nothing accrued is recalculated. Decided 2026-12-13
- **The balance may go negative.** Paid vacation beyond it is allowed — vacation in advance — and the
  manager is warned with what the balance will become before saving. What happens to a negative
  balance when somebody leaves is settled outside the product. Decided 2026-12-13

Calculated when read, never stored. Unpaid vacation and sick leave do not touch it.

## The amount of paid vacation

**The system suggests average daily earnings times the days of the vacation:**

```
earnings     = shifts + salaries of the employee in the organisation,
               over the 12 full calendar months before the vacation starts
days         = calendar days of those months − days of absence in them
daily        = earnings / days
suggested    = daily × days of the vacation
```

- **Absence amounts are not earnings.** Vacation pay does not feed the next vacation's average
- **Less than twelve months** — the period starts on the first day the employee held a role in the
  organisation
- **No full month at all** — the suggestion is zero and the manager enters the amount

Full calendar months rather than closed ones, decided 2026-12-03: the first release has no month
close, and the average must not wait for one — see [first feature](../../first-feature.md).

**Somebody with `payroll.edit` may change it.** The row keeps both the suggestion and the final
amount; when they differ, the employee sees both — their pay has to stay explainable, see
[pay](pay.md).

The amount is calculated once, when the absence is written, and stored. It is a payment decided on a
date: recalculating it later — after an old shift is corrected, for instance — would move an amount
already paid. **Changing the dates recalculates the suggestion.** If the final amount was never changed by hand,
it follows the new suggestion; if it was, it stays and is shown as differing from the calculation,
for somebody with `payroll.edit` to settle.

Sick leave has no suggestion. Its amount is what the organisation pays and is entered by hand with
`payroll.edit`; until then it counts as zero and is shown as waiting for an amount, so
the rules for who pays which days of sickness stay with the accountant rather than in the product.

## Which month carries it

**The amount is split by days.** A vacation from 25 November to 8 December puts 6/14 of its amount
into November and 8/14 into December. The cost lands in the month the employee was away. The
months' shares add up to the amount to the cent — see [pay](pay.md#rounding).

An absence touching a closed month cannot be created, changed or removed — see
[periods](../economics/periods.md). A late absence is entered from the open month on.

## Which point carries it

**In proportion to what the employee earned at each point** over the same months the average is taken
from: shifts at a point, plus salary shares charged to it — see [pay](pay.md). Where they earned is
where their absence costs.

- Earnings from salaries of organisation roles make the same part of the amount a shared cost of the
  organisation, distributed by working days — see [profit](../economics/profit.md)
- **No earnings in the period** — a new employee — the amount goes equally to the points of their
  roles valid on the first day of the absence, or to shared costs when they have none

Calculated when the report is read. Once months close, the rows it reads are frozen; until then a
correction to an old shift moves it — see [first feature](../../first-feature.md).

