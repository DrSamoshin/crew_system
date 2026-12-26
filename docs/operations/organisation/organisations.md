---
title: organisations, vacation_norms
type: reference
tags: [crew_system, operations, entity, organisation, tenant]
sources: []
related: [../staff/pay-taxes.md, _index.md, ../staff/absence.md, ../../configuration.md, tenancy.md, income-and-costs.md, organisation-incomes.md, ../points/points.md, ../schema.md, ../_todo.md, ../staff/absences.md, ../access/memberships.md, ../catalog/product-categories.md, ../economics/periods.md, ../economics/costs-tables.md, ../access/rights-and-roles.md, ../../web/platform.md, ../../web/organisation.md]
updated: 2026-12-26
stable: false
---

# organisations, vacation_norms

One coffee business, and the tenant boundary. Every other row in the system reaches an organisation,
directly or through a point — see [tenancy](tenancy.md).

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `name` | `VARCHAR(100) NOT NULL` | |
| `description` | `TEXT` | |
| `is_active` | `BOOLEAN NOT NULL DEFAULT true` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

## Rules

- **Deactivation is reversible**: the platform deactivates and reactivates an organisation with
  `platform.orgs.edit`, and nothing is removed either way — see [web](../../web/platform.md#organisations)
- **A deactivated organisation disappears for its employees**, the owner included: every request
  under `/v1/orgs/{org_id}` from them answers 404, Mine included, as for an organisation they do not
  belong to; it is left out of choosing an organisation, and its open invitations are refused as
  expired. A platform role still enters it, with the bar that marks somebody else's organisation
  and every action in the audit log. One condition in the access check — the organisation is active
  unless the right comes from a platform role. Decided 2026-12-13
- **An organisation is never deleted, only deactivated.** Orders, movements and reports reference it
  for as long as they exist
- **Its name and settings change with `org.settings.edit`; it is deactivated only by the platform**,
  with `platform.orgs.edit` — see [rights-and-roles](../access/rights-and-roles.md#features-of-the-first-release)
- **It carries no currency.** See below

## Currency is an environment setting

One currency for a whole deployment, read from configuration rather than stored against a business.

**The web learns it from `/v1/me/organisations`**, which it reads right after signing in: the answer
carries `currency`, the ISO 4217 code of the deployment (for example `EUR`), next to `platform`.
Amounts stay bare decimal strings; the web formats them with the code. One place sets the currency —
the backend's configuration. Decided 2026-12-19

**The consequence is a boundary of the product, not of the schema:** one installation serves
businesses trading in one currency, and a coffee shop in another country needs another installation.
Nothing about tenancy changes — an organisation is still where one business ends — but the set of
businesses one deployment can hold is narrower than it looked.

Currency never reached the design discussion at all, because a single business does not need to say
what it trades in. It surfaced on the first table, which is the ordinary way of things.

## No timezone here

Only points have one. A sale belongs to the day of its point, that day belongs to a month, and an
organisation's month is the union of its points' months — so a sale never lands in one month at a
point and another at the organisation.

Nothing is left for an organisation's timezone to govern. The close is attempted on the fifth of the
following month, days away from any midnight, so the boundary it would have decided does not
matter — see [month-close](../economics/month-close.md).

## Settings are columns, and are data

**The first setting is the vacation norm**, decided 2026-12-02. It differs between businesses — by
country and by contract — so it is data rather than [configuration](../../configuration.md). It is a
value, not a practice: every business accrues vacation the same way, only the number differs — see
[concept](../overview/concept.md#an-opinionated-product).

**Settings live as columns on this table** — a table beside it would be a second row to keep in step
for one number — **except a setting whose change must not reach back in time.** Such a value is a row
with a period, like every value that is both fixed and revised — see
[schema](../schema.md#conventions). The vacation norm is the first: it became a table on 2026-12-13,
see below.

## `vacation_norms`

The days of paid vacation an employee accrues per year, and from when.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `days_per_year` | `SMALLINT NOT NULL` | Calendar days. `CHECK (days_per_year >= 0)` |
| `starts_on` | `DATE NOT NULL` | In force from this day until the next row's |
| `created_by` | `UUID REFERENCES users(id)` | Null for the row written with the organisation |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL` | |

- `UNIQUE (org_id, starts_on)`. The norm in force on a day is the row with the latest `starts_on` not
  after it
- **A new organisation gets one row**, 24 days from the day it is created — the default, changed
  like any other value
- **A change is a new row from today or a later day.** Rows already in force are not edited and none
  is added in the past, so a change never re-accrues balances already accrued — see
  [absence](../staff/absence.md#the-vacation-balance)
- **"Today" is the UTC day**, as for the organisation's first row: an organisation has no timezone,
  see above. Decided 2026-12-14
- **A row not yet in force can be corrected:** a new row from a later day replaces the row from that
  same day, if there is one. A row from today is already in force and is not replaced. Decided
  2026-12-14
- **Changed with `org.settings.edit`** — see
  [rights-and-roles](../access/rights-and-roles.md#features-of-the-first-release)

The one earlier candidate — the cabinet's colours and mark — is gone: there is no per-network
branding anywhere, see [cabinet](../customers/cabinet.md).

## Not modelled

A legal name, a registration number and an address.
