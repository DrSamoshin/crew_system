---
title: Crew System
type: topic-index
tags: [crew_system, projects]
sources: []
related: [_todo.md, operations/_index.md, configuration.md]
external:
  - https://github.com/DrSamoshin/my_docs/blob/3ffadce6e4a43aa9b15657dde4f3cb7feb74b020/docs/wiki/topics/agentic-development/_index.md
  - https://github.com/DrSamoshin/my_docs/blob/3ffadce6e4a43aa9b15657dde4f3cb7feb74b020/docs/wiki/topics/crew/_index.md
  - https://github.com/DrSamoshin/my_docs/blob/3ffadce6e4a43aa9b15657dde4f3cb7feb74b020/docs/wiki/topics/crew/crew_operations/_index.md
updated: 2026-12-07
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

## Project

- [configuration.md](configuration.md) — what lives outside the database, and the rule for deciding

## Relation to the Crew platform

Crew System is not part of crew (the `crew` topic, see `external`) and shares no deployment, database or client
with it. The topic `crew/crew_operations` (see `external`) describes a different service, planned earlier, whose
code was committed on 2026-08-17/18 and never deployed. Whether that topic is retired in favour of this one is an open decision — see
[_todo.md](_todo.md).
