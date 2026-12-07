---
title: absences
type: reference
tags: [crew_system, operations, entity, staff, absence, vacation, sick-leave]
sources: []
related: [_index.md, absence.md, positions.md, shifts.md, calendar.md, ../access/people.md, ../organisation/organisations.md, ../economics/periods.md, ../schema.md]
updated: 2026-12-02
stable: false
---

# absences

A person away from work in one organisation — see [absence](absence.md).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `person_id` | `UUID NOT NULL REFERENCES people(id)` | |
| `kind` | `VARCHAR(20) NOT NULL` | `paid_vacation`, `unpaid_vacation` or `sick_leave` |
| `starts_on` | `DATE NOT NULL` | |
| `ends_on` | `DATE NOT NULL` | Inclusive |
| `calculated_amount` | `NUMERIC(10,2)` | The system's suggestion. Paid vacation only |
| `amount` | `NUMERIC(10,2) NOT NULL` | What is paid. Starts as the suggestion |
| `created_by` | `UUID NOT NULL REFERENCES people(id)` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

## Rules

- `CHECK (ends_on >= starts_on)`, `CHECK (amount >= 0)`
- `CHECK (kind = 'paid_vacation' OR calculated_amount IS NULL)` — only paid vacation has a
  suggestion
- `CHECK (kind <> 'unpaid_vacation' OR amount = 0)`
- **Absences of one person in one organisation do not overlap:**

  ```sql
  EXCLUDE USING gist (
    org_id WITH =, person_id WITH =,
    daterange(starts_on, ends_on, '[]') WITH &&
  )
  ```

- **Across organisations they may overlap.** A person working for two businesses is absent from each
  separately — see [people](../access/people.md)
- **The person holds a valid position in the organisation** on every day of the absence, checked on
  write — see [positions](positions.md)
- **No shift assignment of the person falls inside it**, checked on write — see [shifts](shifts.md)
- **Every day of it lies in an open period**, for create, change and delete — see
  [periods](../economics/periods.md)
- **`amount` is stored, not derived.** It is a payment decided on a date; recomputing it after
  another month closes would change what was paid

## What is not stored

The vacation balance, the split of an amount by month, its distribution by point and the reduction
of salaries are all calculated when read — see [absence](absence.md).
