---
title: Configuration
type: reference
tags: [crew_system, configuration, environment, deployment, secrets]
sources: []
related: [_index.md, _todo.md, operations/organisation/organisations.md, operations/access/authentication.md, operations/customers/identification.md, operations/economics/month-close.md, operations/staff/absence.md, architecture.md]
updated: 2026-12-02
stable: false
---

# Configuration

Values that live outside the database, because they belong to an installation rather than to a
business.

## The rule for what goes where

| Differs between | Lives in |
|---|---|
| Deployments, same for every business in one | Configuration |
| Businesses in one deployment | The database |

**An organisation has settings; they are not configuration.** A value one business holds differently
from its neighbour is data — a row it owns and its people can change — while configuration is what
an installation is given before anybody signs in. The distinction matters because the two are
changed by different people at different times, and a value in the wrong one is either unreachable
or editable by the wrong hands.

The first such setting is the vacation norm, a column on
[organisations](operations/organisation/organisations.md#settings-are-columns-and-are-data): days of
paid vacation differ by country and contract, so they are data — see
[absence](operations/staff/absence.md#the-vacation-balance). There is no per-network branding, so
the cabinet needs no colours from anybody — see [cabinet](operations/customers/cabinet.md).

A settable value is still not a way to make a **practice** differ between businesses. The product
applies one practice to all of them, and a setting that reopened that is the variation it refuses —
see [concept](operations/overview/concept.md#an-opinionated-product).

Currency is what made the rule necessary. It looked like a column on an organisation and turned out
to be an environment value, which narrowed the product: **one installation serves one currency**,
and a business trading in another needs another installation.

## What is configured so far

Assembled from what the design already requires, not from a template.

| Value | Why |
|---|---|
| **Currency** | One per deployment — see [organisations](operations/organisation/organisations.md#currency-is-an-environment-setting) |
| **Database connection** | |
| **Public address** | The web, the cabinet and every tablet reach one host |
| **OAuth credentials** for Google and Apple | People and guests sign in with no passwords — see [authentication](operations/access/authentication.md) |
| **Token lifetimes** | Access and refresh for a person and for a device |
| **Connection code lifetime and rate limit** | A tablet's six digits are short-lived and throttled |
| **Order link lifetime** | Single-use and short-lived, or a photographed screen takes the order — see [identification](operations/customers/identification.md) |
| **The day a month close is attempted** | The fifth of the following month is a figure, not a law — see [month-close](operations/economics/month-close.md) |

Acquiring rates are **not** here: they differ between businesses and are data — see
[costs](operations/economics/costs.md#the-cost-of-selling-is-calculated-not-entered).

## Secrets

Never in git. Which store holds them, and how they reach a running process, is part of deployment
and is not described yet.

## Not described

- **Deployment** — where it runs, what builds it, what deploys it
- **Environments** — whether there is anything besides one production installation
- **How configuration is supplied** — environment variables, a file, or something else

All three are recorded in [_todo.md](_todo.md).
