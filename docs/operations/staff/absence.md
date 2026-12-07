---
title: Absence
type: page
tags: [crew_system, operations, staff, absence, vacation, sick-leave, payroll]
sources: []
related: [_index.md, absences.md, pay.md, positions.md, shifts.md, timesheet.md, calendar.md, ../economics/profit.md, ../economics/periods.md, ../organisation/organisations.md, ../access/rights-and-roles.md, ../_todo.md, events.md]
updated: 2026-12-02
stable: false
---

# Absence

Days a person is away from work: paid vacation, unpaid vacation and sick leave. An absence blocks
shifts, reduces salaries and, when it is paid, is a labour cost of its own. Decided 2026-12-02.

## Three kinds

| Kind | Amount | Uses the vacation balance |
|---|---|---|
| **Paid vacation** | Suggested by the system from average earnings, editable | Yes |
| **Unpaid vacation** | Always zero | No |
| **Sick leave** | Entered by the manager | No |

The kind is chosen when the absence is created in a person's [calendar](calendar.md). Every kind
blocks shifts and reduces salaries in the same way; they differ only in money and in the balance.

**An absence belongs to a person in an organisation**, not to one of their positions. A person
holding several positions is away from all of them at once.

**A manager records it.** The `edit` right of the absences feature of the organisation —
`org.absences.edit`, see [rights-and-roles](../access/rights-and-roles.md). A person does not
request their own absence in the system.

Days are calendar days, from the first to the last inclusive. Absences of one person in one
organisation do not overlap.

## An absence blocks shifts

**Nobody is assigned to a shift on a day of their absence.** The check runs both ways:

- An assignment whose shift date falls inside an absence of that person in that organisation is
  refused
- An absence covering days on which the person is already assigned is refused, naming those
  assignments. The manager removes them first, so a shift never loses a person without anybody
  deciding it

## An absence reduces every salary

A salary is a fixed sum per month, worked on the days of its weekly schedule — see
[positions](positions.md). For each salary position separately:

```
salary × (schedule days in the month − absence days on schedule days) / schedule days in the month
```

A buyer's salary worked only on Mondays is untouched by sick leave from Tuesday to Thursday. The
reduction applies to all three kinds: on paid vacation the person is paid the vacation amount
instead of the salary, not on top of it.

## The vacation balance

**An organisation has a norm** — vacation days per year, a column on
[organisations](../organisation/organisations.md). The balance of a person in that organisation:

```
accrued = norm × days holding any valid position in the organisation / 365
used    = days of paid vacation
balance = accrued − used
```

Calculated when read, never stored. Unpaid vacation and sick leave do not touch it.

## The amount of paid vacation

**The system suggests average daily earnings times the days of the vacation:**

```
earnings     = shifts + salaries of the person in the organisation,
               over the 12 closed months before the vacation starts
days         = calendar days of those months − days of absence in them
daily        = earnings / days
suggested    = daily × days of the vacation
```

- **Absence amounts are not earnings.** Vacation pay does not feed the next vacation's average
- **Less than twelve months** — the period starts on the first day the person held a position in the
  organisation
- **No closed month at all** — the suggestion is zero and the manager enters the amount

**The manager may change it.** The row keeps both the suggestion and the final amount; when they
differ, the person sees both — their pay has to stay explainable, see [pay](pay.md).

The amount is calculated once, when the absence is written, and stored. It is a payment decided on a
date: a later month closing would otherwise move an amount already paid. Changing the dates
recalculates the suggestion; the final amount is not replaced silently, the manager confirms it.

Sick leave has no suggestion. Its amount is what the organisation pays and is entered by hand, so
the rules for who pays which days of sickness stay with the accountant rather than in the product.

## Which month carries it

**The amount is split by days.** A vacation from 25 November to 8 December puts 6/14 of its amount
into November and 8/14 into December. The cost lands in the month the person was away.

An absence touching a closed month cannot be created, changed or removed — see
[periods](../economics/periods.md). A late absence is entered from the open month on.

## Which point carries it

**In proportion to what the person earned at each point** over the same months the average is taken
from: shifts at a point, plus salary shares charged to it — see [pay](pay.md). Where they earned is
where their absence costs.

- Earnings from salaries with no points make the same part of the amount a shared cost of the
  organisation, distributed by working days — see [profit](../economics/profit.md)
- **No earnings in the period** — a new person — the amount goes equally to the points of their
  positions valid on the first day of the absence, or to shared costs when they have none

Calculated when the report is read, from rows that are frozen once their months close.

## Open

Whether paid vacation beyond the balance is refused, and what a change of the norm does to balances
already accrued — see [_todo.md](../_todo.md).
