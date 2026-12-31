---
title: Deployment
type: reference
tags: [crew_system, deployment, kubernetes, argocd, ci, environments, rollback]
sources: []
related: [_index.md, production-runbook.md, _todo.md, architecture.md, configuration.md, first-feature.md, operations/access/memberships.md, operations/access/rights-and-roles.md, operations/access/audit.md, web/platform.md]
external:
  - https://github.com/DrSamoshin/my_docs/blob/main/docs/wiki/topics/agentic-development/quality-gates.md
  - https://github.com/DrSamoshin/my_docs/blob/main/docs/wiki/topics/agentic-development/principles.md
  - https://github.com/DrSamoshin/my_docs/blob/main/docs/wiki/topics/crew/crew_infrastructure/cicd/_index.md
  - https://github.com/DrSamoshin/my_docs/blob/main/docs/wiki/topics/crew/crew_infrastructure/secrets/_index.md
updated: 2026-12-31
stable: false
---

# Deployment

Where Crew System runs, how a merged change reaches production, and how it is taken back. Decided
2026-12-13. Every merge deploys on its own and every failure rolls back on its own; nobody is
involved in either. The guarantees this relies on are the quality gates of the agentic-development
process (see `external`).

## Where it runs

**Its own DigitalOcean Kubernetes cluster**, shared with nothing. Crew System has its own deployment
and database, separate from the Crew platform, and when Crew is retired its cluster goes without
touching this one.

| Part | What |
|---|---|
| Address | `https://app.crewservices.org` — the web at `/`, the API at `/v1` |
| Cluster | DOKS `crew-system`, Crew System only, region `fra1`, one node `s-2vcpu-4gb-intel` |
| Database | Managed PostgreSQL 18 `crew-system-db`, one node, in the cluster's VPC; its firewall admits the cluster only |
| Entry | ingress-nginx behind one DigitalOcean Load Balancer, `crew-system-lb`; DNS of `crewservices.org` at DigitalOcean |
| TLS | cert-manager with Let's Encrypt (`ClusterIssuer` `letsencrypt-prod`, HTTP-01 through the ingress) |
| Delivery | ArgoCD in the cluster, automatic sync with self-heal |
| Images | GitHub Container Registry, `ghcr.io/drsamoshin/crew-system`, private; the cluster pulls with a read-only token kept as a sealed secret |
| Secrets | Sealed Secrets controller in the cluster |

Created 2026-12-20. **One node** keeps the cost down while only the owner uses production; a node
replaced by an upgrade takes the service down for its restart. **The Load Balancer** gives the
address a fixed IP: a node's own IP changes when the node is replaced. A second node is added when
the coffee shops move to Crew System.

The shape repeats the Crew platform's CI/CD (see `external`), which is known and documented, with
two additions: checks after deploy and a rollback CI performs on its own.

## One image

**The web is built into the Go binary** with `go:embed`, and the one process serves `/` and `/v1`.
The web and the API are always the same version, there is one rollback rather than two, and one host
needs no CORS. See [architecture](architecture.md).

## Two repositories

| Repository | Holds | Who writes |
|---|---|---|
| `crew_system` | Code. CI builds, checks and deploys from here, with no access to the cluster | Agents, through pull requests |
| `crew_system_infra` | The Helm chart, `values-prod.yaml` with the image tag and configuration, sealed secrets | CI writes the image tag; everything else is the owner's, through a pull request |

**ArgoCD watches `crew_system_infra` only.** It is the one place production learns what to run. A
separate repository keeps deploy commits out of the product's history, and `main` of `crew_system`
accepts nothing but pull requests.

## Health probes

**Two infrastructure endpoints, outside `/v1` and outside the API contract** — they belong to the
platform that runs the service, not to the product. Decided 2026-12-13.

| Path | Answers 200 when | Used by |
|---|---|---|
| `/health/live` | The process is up; nothing else is checked | Kubernetes liveness: a failing pod is restarted |
| `/health/ready` | The database answers | Kubernetes readiness: a pod takes traffic only then; the checks after deploy |

`/v1/version`, the commit sha, is part of the contract: CI waits on it after a deploy.

## Before merge

On every pull request to `crew_system`:

1. `make generate` — the code generated from the contract and the SQL — then the build
2. Linters
3. Unit tests of the backend and the web (Vitest), and integration tests against PostgreSQL in the runner
4. Migrations applied to an empty database, then seeds
5. Dependency audit and secret scanning

A failure of any of them stops the merge. Formatting and the guard on `docs/` run earlier, in the
pre-commit hook of the agent's session; end-to-end tests and ephemeral environments are not built
for now.

## After merge

1. **Close** — CI closes the task the pull request names with `Closes #<n>`, and each task that waited only for it may be
   started: its code is on `main`. A merge made with the workflow's token does not close the issue by itself. An issue
   labelled `deploy-blocked` is not closed here. Before the deploy since 2026-12-31
2. **Build** — the image is pushed as `main-<sha>`; a push that fails is tried again
3. **Deploy** — CI commits the tag to `crew_system_infra` with a deploy key that can write to that
   repository only
4. **Roll out** — ArgoCD performs a rolling update with `maxUnavailable: 0`. A new pod applies
   migrations first, under an advisory lock and each in its own transaction, and takes traffic only
   when `/health/ready` reports the database reachable. Old pods serve until the rollout ends
5. **Wait** — CI polls `/v1/version` in production until it reports the new `sha`, for about ten
   minutes. No ArgoCD credential is needed
6. **Check** — read-only checks against production: `/health/live`, `/health/ready`, service endpoints. No real
   data is touched
7. **On failure or timeout** — CI reverts the tag commit in `crew_system_infra`, ArgoCD returns the
   previous image, CI waits for the previous `sha`, and opens a `type:bug` with `p0` and
   `deploy-blocked`, linking the run
8. **Finish** — after a healthy deploy CI labels the task `status:deployed`, closes a `deploy-blocked` issue, and closes
   the story with its last task

**Rollback restores code only.** The schema stays, which is safe because every migration follows
the expand–contract plan (see `external`).

**A failed migration** leaves the new pod never ready while the old ones keep serving; the wait
times out and the rollback runs. PostgreSQL rolls DDL back with its transaction, so the schema is
never left half changed.

## One merge, one deploy

**The next merge waits until the previous deploy is confirmed healthy.** A failed deploy then points
at exactly one pull request. Deploys form a strict queue with nothing skipped; with a night's worth
of tasks the wait is minutes.

**A pull request merges as soon as the last thing it waited for is there**, whichever that is: its checks
end, it stops being a draft, or `needs-owner` is taken off it. A draft waits for the owner's answer
with its checks already green, so marking it ready runs them again, and their end starts the merge; the schedule every half
hour stays as a net for what no event reached. What may merge does not change: open, not a draft,
without `needs-owner`, from a task branch, with every required check green. Decided 2026-12-26.

## Deploy freeze

After a rollback the faulty code is still on `main`, and the next merge would build it again. So
while an issue labelled `deploy-blocked` is open:

- **Nothing merges except the pull request that closes it.** Other pull requests pass their gates
  and wait
- **The fix goes forward**, not by reverting the commit: a revert breaks on a migration already
  applied in production and can conflict with later merges, while a fix passes the same gates as
  everything else
- **When the fix deploys and its checks pass**, the freeze lifts and the waiting pull requests merge
  one by one

## Environments

| Environment | What it is | Data |
|---|---|---|
| **Production** | The cluster above | Real |
| **CI** | PostgreSQL in the runner for the tests of a pull request, removed with the run | Seeds and test data only |
| **Local** | The same Docker setup on a developer's machine | Seeds and test data only |

**Local runs the production code, unchanged.** No sign-in that works only locally, no switch that
exists only for development: locally a person signs in with Google through an OAuth client of their
own — Apple stays off, as it does not return to `localhost` — and becomes the first administrator with
the same command as in production. Decided 2026-12-13; Apple off locally decided 2026-12-15.
Test data for a local run is added later — see [_todo](_todo.md#open-decisions).

**There is no staging.** Nothing is deployed anywhere between a pull request and production. How
configuration reaches each environment is in [configuration](configuration.md).

## One-time setup

Done once by hand on 2026-12-20; the commands, names and keys are in the [production runbook](production-runbook.md):

- The cluster, the managed database, DNS and the TLS certificate
- ArgoCD and its application pointing at `crew_system_infra`
- The Sealed Secrets controller, **with its private key saved outside the cluster** — in the
  owner's password manager. A cluster lost together with that key means every secret is sealed again
- The deploy key from `crew_system` to `crew_system_infra`
- **The first platform Administrator.** After the owner signs in once and exists as an ordinary user,
  a command in the binary grants the role:

  ```bash
  kubectl exec deploy/crew-system -- crew-system admin grant <user-id>
  ```

  Every later administrator is appointed by an administrator. The command is recorded in the [audit](operations/access/audit.md)
  log — see [memberships](operations/access/memberships.md#platform_assignments)
