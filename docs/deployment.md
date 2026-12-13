---
title: Deployment
type: reference
tags: [crew_system, deployment, kubernetes, argocd, ci, environments, rollback]
sources: []
related: [_index.md, _todo.md, architecture.md, configuration.md, first-feature.md, operations/access/memberships.md, operations/access/rights-and-roles.md, operations/access/audit.md, web/platform.md]
external:
  - https://github.com/DrSamoshin/my_docs/blob/main/docs/wiki/topics/agentic-development/quality-gates.md
  - https://github.com/DrSamoshin/my_docs/blob/main/docs/wiki/topics/agentic-development/principles.md
  - https://github.com/DrSamoshin/my_docs/blob/main/docs/wiki/topics/crew/crew_infrastructure/cicd/_index.md
  - https://github.com/DrSamoshin/my_docs/blob/main/docs/wiki/topics/crew/crew_infrastructure/secrets/_index.md
updated: 2026-12-13
stable: false
---

# Deployment

Where Crew System runs, how work reaches production, and how it is taken back. Decided 2026-12-13.
Agents merge their work into `dev` on their own; **what reaches production is the owner's decision**,
taken after looking at it in a preview. A fix for a bug in production is the one path that does not
wait for the owner. The guarantees this relies on are the quality gates of the agentic-development
process (see `external`).

## Where it runs

**Its own DigitalOcean Kubernetes cluster**, shared with nothing. Crew System has its own deployment
and database, separate from the Crew platform, and when Crew is retired its cluster goes without
touching this one.

| Part | What |
|---|---|
| Cluster | DOKS, Crew System only: production and previews |
| Database | Managed PostgreSQL: the production database, and a database per preview |
| Delivery | ArgoCD in the cluster, automatic sync with self-heal |
| Images | GitHub Container Registry, `ghcr.io/drsamoshin/crew-system` |
| Secrets | Sealed Secrets controller in the cluster |

The shape repeats the Crew platform's CI/CD (see `external`), with additions: two branches, a preview
on request, checks after deploy and a rollback CI performs on its own.

## One image

**The web is built into the Go binary** with `go:embed`, and the one process serves `/` and `/v1`.
The web and the API are always the same version, there is one rollback rather than two, and one host
needs no CORS. See [architecture](architecture.md).

**An image is built once and promoted**, never rebuilt: production runs the very image the owner
looked at in the preview.

## Two repositories

| Repository | Holds | Who writes |
|---|---|---|
| `crew_system` | Code. CI builds, checks and deploys from here, with no access to the cluster | Agents, through pull requests |
| `crew_system_infra` | The Helm chart, `values-prod.yaml` with the image tag and configuration, sealed secrets, the preview template | CI writes image tags; everything else is the owner's, through a pull request |

**ArgoCD watches `crew_system_infra` only.** It is the one place the cluster learns what to run.

## Two branches

**`main` is production; `dev` collects the work waiting for it.** Decided 2026-12-13.

| Path | From → to | Gates | Who merges |
|---|---|---|---|
| A task | its branch → `dev` | Before merge, below | CI, automatically |
| A preview | `dev` → an ephemeral environment | — | The owner, on request |
| A promotion | `dev` → `main` → production | Before merge, and the owner's approval | The owner |
| A fix | its branch → the branch where the bug was found | Before merge | CI, automatically; escalation-list fixes wait for the owner |
| Documentation | the sync → `main` → `dev` | — | CI, automatically |

- **`main` changes only by a promotion, a fix or the documentation sync**, always through a pull
  request
- **`main` is merged back into `dev` automatically** after every one of them, so agents working on
  `dev` always have current documentation and every fix

## Before merge

On every pull request, to `dev` or to `main`:

1. Backend and web tests; generated code matches what is committed
2. Migrations applied to an empty database, then seeds
3. The image built, and end-to-end tests against an ephemeral environment in the runner — the
   application and PostgreSQL in Docker

A failure of any of them stops the merge. A merge into `dev` builds the image `dev-<sha>`.

## A preview

**An ephemeral environment on DigitalOcean, on the owner's request**, to look at the interface before
production.

- **Every morning, after the night's cycle, a promotion pull request from `dev` to `main` opens on
  its own**, listing the tasks it carries
- **The label `preview` on it** brings up a namespace in the cluster with the current `dev` image, a
  database of its own filled with seeds, at an address such as `dev.preview.<domain>`
- **It is removed** when the label is taken off, when the pull request merges or closes, or after
  8 hours
- **No real data, ever.** A preview has seeds and whatever the owner creates while looking

**Nothing is deployed to a preview but `dev`.** It is not a staging environment that lives on; it
exists while somebody is looking.

## A promotion

**The owner approves the promotion pull request and it merges.** Production then receives the image
already built from that `dev` commit — the one the preview ran:

1. **Deploy** — CI commits the tag to `crew_system_infra` with a deploy key that can write to that
   repository only
2. **Roll out** — ArgoCD performs a rolling update with `maxUnavailable: 0`. A new pod applies
   migrations first, under an advisory lock and each in its own transaction, and takes traffic only
   when `/health/ready` reports the database reachable. Old pods serve until the rollout ends
3. **Wait** — CI polls `/v1/version` in production until it reports the new `sha`, for about ten
   minutes. No ArgoCD credential is needed
4. **Check** — read-only checks against production: health, readiness, service endpoints. No real
   data is touched
5. **On failure or timeout** — CI reverts the tag commit in `crew_system_infra`, ArgoCD returns the
   previous image, CI waits for the previous `sha`, and opens a `type:bug` with `p0` and
   `deploy-blocked`, linking the run

A promotion carries everything in `dev`; there is no taking part of it. Work the owner does not want
in production is fixed or reverted in `dev` first.

**Rollback restores code only.** The schema stays, which is safe because every migration follows
the expand–contract plan (see `external`).

**A failed migration** leaves the new pod never ready while the old ones keep serving; the wait
times out and the rollback runs. PostgreSQL rolls DDL back with its transaction, so the schema is
never left half changed.

## A fix

**A fix goes into the branch where the bug was found.** Decided 2026-12-13.

- **Found in production** — errors in production, a complaint from a coffee shop — a branch from
  `main` and a pull request to `main`. It merges automatically after its gates and deploys at once,
  as a promotion does; then `main` flows back into `dev`
- **Found in `dev`** — in work not yet promoted: what the bug hunter finds in recent changes, what the
  owner sees in a preview — a branch from `dev` and a pull request to `dev`. It reaches production with
  the next promotion
- **Found in both** — fixed in `main`; the merge back carries it to `dev`

A fix that touches the escalation list (see `external`) waits for the owner before it merges, wherever
it goes.

## One deploy at a time

**A deploy to production waits until the previous one is confirmed healthy**, whether it is a
promotion or a fix. A failed deploy then points at exactly one pull request.

## Deploy freeze

After a rollback the faulty code is still on `main`, and the next deploy would build on it. So while an
issue labelled `deploy-blocked` is open:

- **Nothing merges into `main` except the pull request that closes it** — a fix from `main`. Work
  keeps merging into `dev`
- **The fix goes forward**, not by reverting the commit: a revert breaks on a migration already
  applied in production and can conflict with later merges, while a fix passes the same gates as
  everything else
- **When the fix deploys and its checks pass**, the freeze lifts

## Environments

| Environment | What it is | Data |
|---|---|---|
| **Production** | The cluster, from `main` | Real |
| **Preview** | A namespace in the cluster, from `dev`, on request, for hours | Seeds and what the owner creates |
| **Ephemeral in CI** | The application and PostgreSQL in Docker inside a CI run, removed with it | Seeds and test data |
| **Local** | The same Docker setup on a developer's machine | Seeds and test data |

**There is no permanent staging.** How configuration reaches each environment is in
[configuration](configuration.md).

## One-time setup

Done once by hand, following a runbook written when it is done:

- The cluster, the managed database, DNS — including a wildcard for previews — and the TLS
  certificates
- ArgoCD, its application for production and its generator of previews, both pointing at
  `crew_system_infra`
- The branches `dev` and `main` with their rules: pull requests only, the gates required, and the
  owner's approval for a promotion into `main`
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
