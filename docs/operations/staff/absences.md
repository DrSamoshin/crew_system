---
title: absences
type: reference
tags: [crew_system, operations, entity, staff, absence, vacation, sick-leave]
sources: []
related: [_index.md, absence.md, ../access/memberships.md, shifts.md, calendar.md, ../access/employees.md, ../organisation/organisations.md, ../economics/periods.md, ../schema.md, pay.md]
updated: 2026-12-13
stable: false
---

# absences

An employee away from work in one organisation — see [absence](absence.md).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `employee_id` | `UUID NOT NULL REFERENCES employees(id)` | |
| `kind` | `VARCHAR(20) NOT NULL` | `paid_vacation`, `unpaid_vacation` or `sick_leave` |
| `starts_on` | `DATE NOT NULL` | |
| `ends_on` | `DATE NOT NULL` | Inclusive |
| `calculated_amount` | `NUMERIC(10,2)` | The system's suggestion. Paid vacation only |
| `amount` | `NUMERIC(10,2)` | What is paid. Starts as the suggestion; null only for a sick leave still waiting for its amount |
| `created_by` | `UUID NOT NULL REFERENCES users(id)` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

## Rules

- `CHECK (ends_on >= starts_on)`, `CHECK (amount >= 0)`
- `CHECK (kind = 'paid_vacation' OR calculated_amount IS NULL)` — only paid vacation has a
  suggestion
- `CHECK (kind <> 'unpaid_vacation' OR amount = 0)`
- `CHECK (kind = 'sick_leave' OR amount IS NOT NULL)` — a null amount counts as zero and is shown as
  waiting for one
- **The kind and dates are written with `absences.edit`; `amount` only with `payroll.edit`** — see
  [absence](absence.md#three-kinds)
- **Absences of one employee do not overlap:**

  ```sql
  EXCLUDE USING gist (
    employee_id WITH =,
    daterange(starts_on, ends_on, '[]') WITH &&
  )
  ```

- **The organisation is the employee's.** A person working for two businesses is two employees, and
  is absent from each separately — see [employees](../access/employees.md)
- **The employee holds a valid role in the organisation** on every day of the absence, checked on
  write — see [employee_roles](../access/memberships.md#employee_roles)
- **No `scheduled` assignment of the employee falls inside it**, checked on write; `missed` ones may — see [shifts](shifts.md)
- **Every day of it lies in an open period**, for create, change and delete — see
  [periods](../economics/periods.md)
- **`amount` is stored, not derived.** It is a payment decided on a date; recomputing it after
  another month closes would change what was paid

## What is not stored

The vacation balance, the split of an amount by month, its distribution by point and the reduction
of salaries are all calculated when read — see [absence](absence.md).
