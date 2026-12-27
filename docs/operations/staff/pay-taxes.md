---
title: Taxes on pay
type: page
tags: [crew_system, operations, staff, payroll, tax]
sources: []
related: [_index.md, pay.md, absence.md, ../economics/costs.md, ../economics/profit.md, ../organisation/organisations.md, ../access/rights-and-roles.md, ../overview/scope.md, ../schema.md, ../_todo.md, ../../first-feature.md, ../../web/payroll.md, ../../web/organisation.md, ../../web/costs.md]
updated: 2026-12-27
stable: false
---

# Taxes on pay

**Pay is entered as what an employee takes home, and costs the organisation more than that.** The
taxes on top are calculated from the organisation's own list of average rates, so the cost of a point
holds the whole of its labour. Decided 2026-12-26. Being built since
2026-12-26 — see [first-feature](../../first-feature.md#in-scope).

The product knows no law: no country, no brackets, no deductions. The owner names each tax and its
rate, as an accountant would tell them. That is why it does not contradict leaving
[tax on the business](../economics/costs.md#tax-is-an-ordinary-cost) to the owner.

## The list of rates

| Name | Rate | Who pays |
|---|---|---|
| Income tax | 13% | Withheld from pay |
| Social fund | 1% | Withheld from pay |
| Social fund | 34% | Paid on top |
| Accident insurance | 0.6% | Paid on top |

- **A name is entered by the owner and never translated**, as a cost category is
- **Withheld from pay**: the employee's part, which the organisation pays for them. **Paid on top**: the
  organisation's part. Both are a percentage of the pay before taxes
- **The same name may stand on both sides** and is then read as one tax — "Social fund, 1% + 34%"
- **One list for every employee.** There is no rate of a person's own and nobody is left out. Somebody
  who invoices instead of being employed holds a role with no pay, and the invoice is a
  [cost](../economics/costs.md) of the point

## In force from a month

**The list is in force from the first day of a month until the next list.** Taxes change with a month,
and a month is never divided between two lists. A change is a whole new list; the months before it
keep theirs.

- **The month may be past, present or future.** A past or present one recalculates every month from it
  to the next list, and the dialog names them before saving. No month is closed yet; once the
  [month close](../economics/month-close.md) exists, a closed month refuses it
- **A second list for the same month replaces the first**, and a list may be deleted: the one before it
  then goes on
- **A list holds at least one tax**; an empty one is refused. Taxes entered by mistake are removed by
  deleting the list. Stopping taxes from a month while keeping the earlier ones is not offered: nobody
  needs it yet. Decided 2026-12-26
- **A month with no list in force** — before the first one, or in an organisation that has none — looks
  as if this page did not exist

## The calculation

For an employee's month, from the total of their [payroll](pay.md#an-employees-payroll-for-a-month):

```
before taxes  = take-home / (1 − the sum of the withheld rates)
each tax      = before taxes × its rate
total         = take-home + every tax
```

| Take-home 1000.00 | Rate | Amount |
|---|---|---|
| Income tax | 13% | 151.16 |
| Social fund, withheld | 1% | 11.63 |
| Social fund, on top | 34% | 395.35 |
| Accident insurance | 0.6% | 6.98 |
| **Total with taxes** | | **1565.12** |

- **On everything the system pays**: salaries, hours, shifts, vacation and sick leave. Sick leave is
  taxed otherwise in many countries; for an average it is left as the rest
- **Each tax of an employee's month is rounded to cents, half-up**, and the total is the sum of the
  rounded lines — see [pay](pay.md#rounding). The figures before rounding are never shown
- **A tax follows the pay it is on.** Each is divided between the points, and the shared part, in
  proportion to the employee's pay charged to each, keeping every cent. A point's labour is then its
  pay and the taxes on it, and so is the shared cost of an office salary
- **Nothing is stored.** The taxes are recalculated with the pay when it is read
- **The average behind [vacation pay](absence.md#the-amount-of-paid-vacation) stays on take-home pay**,
  as it is

**It is an estimate, and is called so.** An accountant withholds less from somebody with a deduction,
and a payslip may differ. The screens say "calculated at the organisation's average rates".

## Where it is seen

- **The month's payroll**, **an employee's calculation** and **My pay**: take-home, each tax and the
  total — see [payroll](../../web/payroll.md)
- **The month report**: a point's labour is the total with taxes, opened into take-home and
  taxes in one sum, decided 2026-12-27 — see
  [costs](../economics/costs.md#what-a-month-costs)
- **An employee sees the taxes on their own pay**, the organisation's part among them, with no right,
  as they see the pay itself. Decided 2026-12-26

**The list is a setting, the amounts are pay, and they are different rights.** Seeing the list needs
`org.settings.view`, changing it `org.settings.edit`, as the vacation norm. The amounts come with the
right to the pay itself, `payroll.view`: in the payroll, and in the labour line of the month report,
which needs it beside `costs.view` — see [costs](../economics/costs.md#rights). A payroll reader
without `settings` does not see the list, and reads the rates in an employee's calculation. Decided
2026-12-26.

## Tables

### `pay_tax_lists`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `starts_on` | `DATE NOT NULL` | The first day of a month. In force until the next list's |
| `created_by` | `UUID REFERENCES users(id)` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

`UNIQUE (org_id, starts_on)`, and a `CHECK` that `starts_on` is the first of a month.

### `pay_tax_rates`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `list_id` | `UUID NOT NULL REFERENCES pay_tax_lists(id)` | |
| `name` | `VARCHAR(100) NOT NULL` | As entered |
| `kind` | `VARCHAR(10) NOT NULL` | `withheld` or `on_top` |
| `percent` | `NUMERIC(5,2) NOT NULL` | Above 0 and up to 100 |
| `position` | `SMALLINT NOT NULL` | The order they were entered in, kept on every screen |

- **The withheld rates of a list add up to less than 100**: at 100 there is nothing left to take home
- **A name stands once on each side** of a list, whatever its case
