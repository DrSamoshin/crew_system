---
title: Crew System
type: topic-index
tags: [crew_system, projects]
sources: []
related: [_todo.md, operations/_index.md, configuration.md, first-feature.md, architecture.md, deployment.md, production-runbook.md, web/_index.md, web/design.md]
external:
  - https://github.com/DrSamoshin/my_docs/blob/main/docs/wiki/topics/agentic-development/_index.md
  - https://github.com/DrSamoshin/my_docs/blob/main/docs/wiki/topics/crew/_index.md
  - https://github.com/DrSamoshin/my_docs/blob/main/docs/wiki/topics/crew/crew_operations/_index.md
updated: 2026-12-20
stable: false
---

# Crew System

A separate project with its own deployment and its own clients: a product for coffee businesses
other than the one that builds it, which they join by invitation from the platform. It runs a coffee business and
answers one question before any other: **what does the organisation earn, and how does each point
contribute to it.**

Everything else in the system exists to make that number true. Sales produce revenue, recipes and
stock produce cost, timesheets produce labour, and the month close makes the result reproducible.
Economics is not a reporting module bolted onto an operational system — it is the purpose, and the
operational parts are its inputs.

## Sub-topics

- [operations](operations/_index.md) — points, staff, stock, supply, economics, customers
- [web](web/_index.md) — the screens of the web client, navigation by rights, and their mock-ups — see [design](web/design.md)

## Project

- [configuration.md](configuration.md) — what lives outside the database, and the rule for deciding
- [first-feature.md](first-feature.md) — the first piece built: staff, shifts, salaries and payroll
- [architecture.md](architecture.md) — the stack, the repository layout and how the code is tested
- [deployment.md](deployment.md) — where it runs, how a merge reaches production and rolls back
- [production-runbook.md](production-runbook.md) — the one-time setup of production as done, the keys, getting in, rebuilding

## Development

Crew System is developed by agents under the process of the `agentic-development` topic (see `external`):

- **Code** — repository `DrSamoshin/crew_system`.
- **Documentation** — this topic is the source of truth; a read-only copy lives in `docs/` of the repository, synced on every push to my_docs main.
- **Tasks** — GitHub Issues of the repository; each documentation sync opens a `type:docs-change` issue that the task planner turns into stories and tasks.

## Relation to the Crew platform

Crew System is not part of crew (the `crew` topic, see `external`) and shares no deployment, database or client
with it. The topic `crew/crew_operations` (see `external`) describes a different service, planned earlier, whose
code was committed on 2026-08-17/18 and never deployed. Whether that topic is retired in favour of this one is an open decision — see
[_todo.md](_todo.md).
