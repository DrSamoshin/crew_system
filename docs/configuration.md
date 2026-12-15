---
title: Configuration
type: reference
tags: [crew_system, configuration, environment, deployment, secrets]
sources: []
related: [_index.md, _todo.md, operations/organisation/organisations.md, operations/access/authentication.md, operations/customers/identification.md, operations/economics/month-close.md, operations/staff/absence.md, architecture.md, deployment.md, operations/access/memberships.md]
updated: 2026-12-15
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

The first such setting is the vacation norm, kept with a period beside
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
| **OAuth credentials** for Google and Apple | People and guests sign in with no passwords — see [authentication](operations/access/authentication.md). Each provider is on when its values are set; at least one is required. Decided 2026-12-15 |
| **Token lifetimes** | A person's access token 60 minutes, refresh token 30 days by default — see [authentication](operations/access/authentication.md#a-person); a device's with devices |
| **Invitation lifetimes** | 7 days for an employee's invitation, 14 for a registration invitation — single-use links with nobody bound to them, so a short life is what limits a leak — see [memberships](operations/access/memberships.md#invitations) |
| **Connection code lifetime and rate limit** | A tablet's six digits are short-lived and throttled |
| **Order link lifetime** | Single-use and short-lived, or a photographed screen takes the order — see [identification](operations/customers/identification.md) |
| **The day a month close is attempted** | The fifth of the following month is a figure, not a law — see [month-close](operations/economics/month-close.md) |

Acquiring rates are **not** here: they differ between businesses and are data — see
[costs](operations/economics/costs.md#the-cost-of-selling-is-calculated-not-entered).

## Defaults live in the code

**Every value has a default in the code, and configuration only overrides it.** Decided 2026-12-13.
Locally and in CI the application runs with nothing configured except what
has no default.

**Secrets and values tied to an environment have no default**: the database connection, the public
address, OAuth credentials and the key that signs tokens. A default secret is a secret in the code,
and a default address is production quietly running on a development one. Without them the
application refuses to start — for OAuth, without the credentials of at least one provider, and
with a provider's values set only in part.

**Feature flags are not configuration.** They are constants in the code and change with a deploy —
see [architecture](architecture.md#feature-flags).

## How a value reaches the process

**Only through environment variables**, read once at start. The application does not know whether
they came from Helm, Docker Compose or a file.

| Environment | Ordinary values | Secrets |
|---|---|---|
| **Production** | `values-prod.yaml` in `crew_system_infra`, rendered by Helm into the pod's environment | Sealed Secrets in the same repository, encrypted with the cluster's key |
| **CI** | The workflow of the pull request checks, with test values | Test values generated in CI; no real secret |
| **Local** | `.env`, ignored by git, copied from `.env.example` | The same `.env` |

- **`.env.example` in `crew_system` is the one list of variables**: each name, what it means and an
  example. This page says why a value is configuration; values for production live only in
  `crew_system_infra`
- **A new variable is added to `.env.example` and to the Compose file in one pull request.** Its
  production value, when it differs from the default, is a pull request to `crew_system_infra`
  approved by the owner — see [deployment](deployment.md#two-repositories)

## Secrets

**Never in git in the clear.** A secret is sealed with the public key of the cluster's Sealed Secrets
controller and committed to `crew_system_infra` encrypted; only the cluster can open it. Production,
secrets included, is rebuilt from git, and agents see that a secret exists without seeing its value.
The controller's private key is kept outside the cluster — see
[deployment](deployment.md#one-time-setup).
