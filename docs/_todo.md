---
title: Crew System
type: todo
tags: [crew_system, todo]
sources: []
related: [_index.md, first-feature.md, architecture.md, operations/_todo.md, operations/overview/scope.md, operations/access/rights-and-roles.md, operations/access/memberships.md]
external:
  - https://github.com/DrSamoshin/my_docs/blob/main/docs/wiki/topics/crew/crew_operations/_index.md
updated: 2026-12-13
stable: false
---

# Open Ideas & Tasks

## Questions from development

Documentation questions found during planning are kept in the code repository, not here:
[open clarification issues](https://github.com/DrSamoshin/crew_system/issues?q=is%3Aissue+is%3Aopen+label%3Atype%3Aclarification).
They are answered by editing this topic; the task planner removes answered questions from the issue.

## Open decisions

- **Relation to `crew/crew_operations`** (see `external`) — that topic plans a multi-tenant back office for a coffee
  business covering organisations, points, members, catalogue, stock and reporting. Its tasks record
  code committed on 2026-08-17/18, never deployed; production still runs the legacy services. With multi-tenancy decided here, the two are now the same shape of product, not merely
  overlapping ones. Either that topic is retired and pointed here, or the two are declared different
  products with a stated difference. Two topics describing the work of coffee shops break the
  single-source-of-truth rule either way.
- **The first screens after registration** — what a new owner sees and sets up first. Registration
  itself is decided — see [memberships](operations/access/memberships.md#registration_invitations)
- **The platform's online shop** — the platform has a shop of its own, separate from any
  organisation's selling. Discussed separately
- **What the base platform role opens** — the shop and news, decided with the shop — see
  [rights-and-roles](operations/access/rights-and-roles.md#the-platform)
- **How the product earns, later** — the first clients use it free; a pricing model and whether a
  billing area exists are decided when that changes

- **How a request names the organisation it acts in** — a path segment, a header or a claim in the
  access token, and what the access token is. Public API — see [architecture.md](architecture.md#api)

## Research Needed

- **Deployment** — where it runs, what builds it, what deploys it. Separate from the Crew platform
  and not described
- **Environments** — whether anything exists besides one production installation
- **How configuration reaches a process** — environment variables, a file, or something else — and
  where secrets are kept. See [configuration.md](configuration.md)
- **Client applications** — the tablet at a point, the web for managers and owners, the guest
  cabinet

## In Progress

- **Review of the whole product before implementation** *(from 2026-11-19)* — stage 1 the system,
  stage 2 the stack and architecture, stage 3 testing, environments and deployment, stage 4 tasks.
  The first release is complete: everything crew does today plus the new design. Access, shifts,
  positions, profit, absences and events are done; the other blocks follow — see [operations/_todo.md](operations/_todo.md).
  The first piece built is staff, shifts, salaries and payroll — see [first-feature.md](first-feature.md).
  Stage 2: the stack, the repository layout and testing are decided — see
  [architecture.md](architecture.md); environments and deployment remain

## Resolved

- **Stack and architecture** *(2026-12-13)* — Go with `net/http`, a spec-first contract through
  `oapi-codegen`, `sqlc` over `pgx`, `goose`, `shopspring/decimal`; React with Vite, TanStack Query and
  a client from `openapi-typescript`; one repository with `api/`, `backend/` and `web/`; tests against
  a real PostgreSQL, no mocked database, seeds as the tests need them — see
  [architecture.md](architecture.md)

- **Where an organisation's settings live** *(2026-12-02)* — as columns on `organisations`. The
  first is the vacation norm — see
  [organisations](operations/organisation/organisations.md#settings-are-columns-and-are-data)

- **Who the product is for** *(2026-11-19)* — external businesses from the first release, not only
  the business that builds it
- **Registering an organisation** *(2026-11-19)* — only by an invitation from the platform; the
  person who accepts it becomes the owner — see
  [memberships](operations/access/memberships.md#registration_invitations)
- **How the product earns, for now** *(2026-11-19)* — it does not: the first clients use it free, so
  the first release has no billing
- **Platform roles** *(2026-11-19)* — a base role given on first sign-in and an administrator who
  sees and does everything, audited — see
  [rights-and-roles](operations/access/rights-and-roles.md#the-platform)

- **Multi-tenancy** *(2026-09-19)* — Crew System is used by coffee businesses other than the one
  that builds it. An organisation is the tenant boundary and isolation is a predicate on every
  query. Consequences are recorded in
  [operations/overview/scope.md](operations/overview/scope.md#one-deployment-many-businesses).
