---
title: Crew System
type: todo
tags: [crew_system, todo]
sources: []
related: [_index.md, first-feature.md, architecture.md, operations/_todo.md, operations/overview/scope.md, operations/access/rights-and-roles.md, operations/access/memberships.md, deployment.md, configuration.md, web/_index.md, web/sign-in.md, web/design.md]
external:
  - https://github.com/DrSamoshin/my_docs/blob/main/docs/wiki/topics/crew/crew_operations/_index.md
updated: 2026-12-26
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
- **The currency of production** — `CURRENCY` is not set there, so amounts are labelled in euros by
  default while the costs imported on 2026-12-26 are in Belarusian roubles. The figures are right, the
  label is not; `CURRENCY=BYN` in the deployment's settings corrects it. Postponed by the owner on
  2026-12-26; worth settling before [Claude](operations/access/claude.md) is turned on, since it will
  name the currency in its answers. See
  [organisations](operations/organisation/organisations.md#currency-is-an-environment-setting)
- **Texts of the Terms of Service and the Privacy Policy** — the sign-in screen links to `/terms`
  and `/privacy`, public pages that are planned but have no text yet. Who the controller of personal
  data is, what is collected (the provider's name and email, the audit log kept for good) and for how
  long, are decided with the texts. The pages are built with a placeholder; the texts are needed
  **before the first outside business is invited**, and the consent line appears with them — see
  [sign-in](web/sign-in.md#sign-in)
- **The Apple mark on the sign-in button** — the providers' official assets are asked for, but
  Apple's mark is not in the repository; the button is built without it for now (2026-12-19).
  Settle it **before the design is released**: Apple's guidelines do not allow the button without
  its mark — see [design](web/design.md#components)
- **"Last updated" on Terms and Privacy** — the mock-up shows the date under the title; where it
  comes from is decided with the texts. Not built until then (2026-12-19)
- **Requests from the contact form** — deferred on 2026-12-19: the form, its line on the sign-in
  screen and the platform's Requests are not in the current release until these are settled. `/contact` collects a company name and a phone, and the
  request reaches the platform administrator. The backend for it is not designed; questions to settle
  first — see [sign-in](web/sign-in.md#the-contact-form):
  - **Storage** — a table of its own (`contact_requests`: company, phone, created_at)? Anything else
    kept with a request, such as the language of the page or where it came from?
  - **Who reads them** — which right opens the list: `platform.orgs.view`, `platform.orgs.edit`, or
    a feature of its own?
  - **Where they are read** — a list on the Platform screen only, or also a notification to the
    administrators (email, Telegram)? If a notification, to whom and through what?
  - **Handling** — does a request have a status (new, contacted, invited, declined), who changed it
    and when, and a note? Does it link to the registration invitation created from it?
  - **Spam** — the form is public with no sign-in: a limit per IP address, a hidden honeypot field,
    a CAPTCHA, or nothing for now?
  - **Validation** — the phone checked as an international number (E.164) or kept as typed? A
    length limit for the company name, as the 100 characters of an organisation's name?
  - **Duplicates** — a second request with the same phone: a new row, or the old one marked?
  - **Personal data** — how long a phone is kept after the request is handled, and whether it is
    deleted then; the Privacy Policy has to say it
  - **Audit** — is a public submission written to the audit log, which today records only actions of
    signed-in people? Are the administrator's changes to a request recorded?
- **Trial access from the contact form** — later, the form may offer a test access instead of only
  a call back; how a trial differs from a registered organisation is open — see
  [sign-in](web/sign-in.md#the-contact-form)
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

- **The icon set of the web client** *(2026-12-19)* — Lucide (`lucide-react`) — see
  [design](web/design.md#components)

- **Where a person lands, and first steps of a new owner** *(2026-12-17)* — no onboarding and no
  home page: an owner always lands in the Points section, a platform
  administrator in Platform administration after signing in, anybody else in the first section they
  may see — see [sign-in](web/sign-in.md#sign-in)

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
