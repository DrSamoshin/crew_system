---
title: Crew System
type: todo
tags: [crew_system, todo]
sources: []
related: [_index.md, first-feature.md, architecture.md, operations/_todo.md, operations/overview/scope.md, operations/access/rights-and-roles.md, operations/access/memberships.md, deployment.md, configuration.md, web/_index.md]
external:
  - https://github.com/DrSamoshin/my_docs/blob/main/docs/wiki/topics/crew/crew_operations/_index.md
updated: 2026-12-14
stable: false
---

# Open Ideas & Tasks

## Questions from development

Documentation questions found during planning are kept in the code repository, not here:
[open clarification issues](https://github.com/DrSamoshin/crew_system/issues?q=is%3Aissue+is%3Aopen+label%3Atype%3Aclarification).
They are answered by editing this topic; the task planner removes answered questions from the issue.

## Open decisions

- **Renew the interaction limit by 2027-06-14** — the code repository is public since 2026-12-14,
  so GitHub Actions is free; issues and comments are limited to collaborators until 2027-06-14,
  because the agents read them. GitHub sets the limit for at most six months: renew it, or decide
  on a lasting guard
- **Test data for a local run** — an organisation, points, roles, employees and a week of shifts
  loaded by one command, so a local run can be clicked through at once. Postponed on 2026-12-13;
  loaded through the same code as production, never a separate path — see
  [deployment](deployment.md#environments)
- **First steps of a new owner** — what guides an owner through an empty organisation after
  registration. A checklist was designed and removed on 2026-12-13, to be thought through later; until
  then the owner lands in the Organisation section
- **Relation to `crew/crew_operations`** (see `external`) — that topic plans a multi-tenant back office for a coffee
  business covering organisations, points, members, catalogue, stock and reporting. Its tasks record
  code committed on 2026-08-17/18, never deployed; production still runs the legacy services. With multi-tenancy decided here, the two are now the same shape of product, not merely
  overlapping ones. Either that topic is retired and pointed here, or the two are declared different
  products with a stated difference. Two topics describing the work of coffee shops break the
  single-source-of-truth rule either way.
- **The platform's online shop** — the platform has a shop of its own, separate from any
  organisation's selling. Discussed separately
- **What the base platform role opens** — the shop and news, decided with the shop — see
  [rights-and-roles](operations/access/rights-and-roles.md#the-platform)
- **How the product earns, later** — the first clients use it free; a pricing model and whether a
  billing area exists are decided when that changes

## Research Needed

- **A test sign-in provider for end-to-end tests** — later, with end-to-end tests: real Google and
  Apple sign-in cannot run in CI, so they will need a stand-in — see
  [deployment](deployment.md#before-merge)
- **Client applications** — the tablet at a point and the guest cabinet. The web for managers,
  owners and employees is described — see [web](web/_index.md)

## In Progress

- **Review of the whole product before implementation** *(from 2026-11-19)* — stage 1 the system,
  stage 2 the stack and architecture, stage 3 testing, environments and deployment, stage 4 tasks.
  The first release is complete: everything crew does today plus the new design. Access, shifts,
  positions, profit, absences and events are done; the other blocks follow — see [operations/_todo.md](operations/_todo.md).
  The first piece built is staff, shifts, salaries and payroll — see [first-feature.md](first-feature.md).
  Stage 2: the stack, the repository layout and testing are decided — see
  [architecture.md](architecture.md); deployment, environments and configuration too — see
  [deployment.md](deployment.md)

## Resolved

- **The web client of the first feature** *(2026-12-13)* — twelve screens, navigation by rights,
  addresses repeating the API, phone first for sign-in and Mine; roles archived rather than deleted; copying a week of shifts; payroll exported to CSV;
  administrators appointed on a screen — see [web](web/_index.md)

- **The organisation in a request, and the access token** *(2026-12-13)* — the organisation is a path segment, `/v1/orgs/{org_id}/...`; the access token is a short-lived signed JWT with only the user, rights loaded on every request — see [architecture.md](architecture.md#api)

- **Deployment** *(2026-12-13)* — its own DOKS cluster; one image with the web inside; GitOps
  through ArgoCD from `crew_system_infra`; CI waits for the new version, checks it and reverts the
  tag on failure; one merge, one deploy; a deploy freeze fixed forward; production plus ephemeral
  environments, no staging; the first administrator by a command — see [deployment.md](deployment.md)
- **Configuration** *(2026-12-13)* — environment variables only; every value has a default in the
  code except secrets and environment-bound values; Sealed Secrets in `crew_system_infra`;
  invitations live 7 and 14 days — see [configuration.md](configuration.md)
- **Feature flags** *(2026-12-13)* — a constant in the code for every feature, `false` while a
  feature is built in parts and `true` from its last task; never deleted; not used to switch off a
  released feature — see [architecture.md](architecture.md#feature-flags)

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
