---
title: Production Runbook
type: reference
tags: [crew_system, deployment, kubernetes, argocd, runbook, operations]
sources: []
related: [_index.md, deployment.md, configuration.md, operations/access/memberships.md]
updated: 2026-12-20
stable: false
---

# Production Runbook

The one-time setup of production, as done on 2026-12-20, and how to repeat it or get into it.
Why it is built this way is in [deployment](deployment.md); this page says how. Every command
runs from the owner's Mac with `doctl` signed in to the DigitalOcean account and `kubectl`, `helm`,
`kubeseal` and `gh` installed.

## What exists

| Part | Name | Where |
|---|---|---|
| Cluster | `crew-system`, DOKS 1.37, one node `s-2vcpu-4gb-intel` | DigitalOcean `fra1`; kube context `do-fra1-crew-system` |
| Database | `crew-system-db`, PostgreSQL 18, one node `db-amd-1vcpu-1gb` | `fra1`, the cluster's VPC; firewall: the cluster only |
| App database | database `crew_system`, owned by user `crew_system` | in `crew-system-db` |
| DNS | zone `crewservices.org`; `A app → 138.68.127.71` | DigitalOcean Networking; the registrar (Hostinger) points NS to DigitalOcean |
| Load Balancer | `crew-system-lb`, `138.68.127.71` | created by ingress-nginx |
| Image | `ghcr.io/drsamoshin/crew-system:main-<sha>` | GHCR, public (it follows the public `crew_system` repository) |
| Infra repository | `DrSamoshin/crew_system_infra`, private | GitHub |

Cluster add-ons, all installed by hand:

| Add-on | Namespace | Installed with |
|---|---|---|
| ingress-nginx | `ingress-nginx` | Helm chart `ingress-nginx/ingress-nginx`, load balancer named `crew-system-lb` |
| cert-manager | `cert-manager` | Helm chart `jetstack/cert-manager` with `crds.enabled=true`; `ClusterIssuer` `letsencrypt-prod` (HTTP-01 through nginx) |
| Sealed Secrets | `kube-system` | `controller.yaml` of the GitHub release (v0.41.2); the Helm repository answered 404 |
| ArgoCD | `argocd` | Helm chart `argo/argo-cd`, without Dex and notifications, `server.insecure=true`; not exposed outside the cluster |

## Keys and secrets

| What | Kept in | Used by |
|---|---|---|
| Sealed Secrets private key | the owner's password manager | restoring the controller in a new cluster |
| ArgoCD read key | deploy key `argocd (read-only)` on `crew_system_infra`; private part in the Secret `repo-crew-system-infra` (namespace `argocd`), not in git | ArgoCD reading the infra repository |
| CI write key | deploy key `crew_system CI (write)` on `crew_system_infra`; private part in the `crew_system` repository secret `INFRA_DEPLOY_KEY` | CI committing `image.tag` |
| `PRODUCTION_URL` | `crew_system` repository variable, `https://app.crewservices.org` | CI waiting for and checking a deploy |
| App secrets | `secrets/crew-system-env.yaml` in `crew_system_infra`, sealed: `DATABASE_URL`, `TOKEN_SIGNING_KEY`, `OAUTH_STATE_KEY`, `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` | the app |
| Image pull | `secrets/ghcr-pull.yaml`, sealed: a classic token with `read:packages` only | the cluster pulling the image; not needed while the image is public |
| Google OAuth client | Google Cloud project `crew-system`, client `crew-system prod`, redirect `https://app.crewservices.org/v1/auth/google/callback`; consent screen in Testing | signing in |
| ArgoCD admin password | the Secret `argocd-initial-admin-secret` until the owner changes it | the ArgoCD UI |

No secret value is written anywhere else. `doadmin`, the database's own administrator, is used
only by hand.

## Sealing a secret

A value is typed at a prompt and sealed with the cluster's key; it never lands in a file in clear.
Run in `bash` (zsh's `read` takes other options):

```bash
bash -c 'read -rsp "Value: " V && echo && kubectl --context do-fra1-crew-system create secret generic crew-system-env --namespace crew-system --from-literal=NAME="$V" --dry-run=client -o yaml | kubeseal --context do-fra1-crew-system --format yaml --merge-into ~/Projects/crew_system_infra/secrets/crew-system-env.yaml'
```

`--merge-into` adds or replaces one key and keeps the others. The change reaches the pod through a
pull request to `crew_system_infra`; the pod reads its environment at start, so a restart follows.

## Getting in

`scripts/port-forward.sh` in `crew_system_infra` opens ArgoCD on `http://localhost:8443` and the
database on `localhost:5433` (through a proxy pod, since the database admits the cluster only) and
prints the users and passwords it reads from the cluster and DigitalOcean. Ctrl+C closes the
forwards and removes the proxy.

## The first administrator

After the owner signs in once:

```bash
kubectl --context do-fra1-crew-system -n crew-system exec deploy/crew-system -- crew-system admin grant <user-id>
```

The user's id is read from `users` in the app database. Done 2026-12-20; the grant is in the audit
log.

## Rebuilding from nothing

1. Create the cluster and the database in `fra1` with `doctl`; add the database firewall rule for
   the cluster (`doctl databases firewalls append <db> --rule k8s:<cluster-id>`)
2. In the database: user and database `crew_system`, then `ALTER DATABASE crew_system OWNER TO
   crew_system` as `doadmin` from a pod in the cluster
3. Apply the saved Sealed Secrets key (`kubectl apply -f <key>.yaml`), then install the controller —
   the existing sealed files open again. With the key lost, every secret is sealed again
4. Install ingress-nginx, then point `A app` at the new load balancer's IP
5. Install cert-manager and the `letsencrypt-prod` issuer
6. Install ArgoCD, create the read deploy key and its repository Secret, apply
   `argocd/application.yaml` from `crew_system_infra`
7. If the database was rebuilt too, `DATABASE_URL` is sealed again; the app applies migrations at
   start

## Costs

Per month, 2026-12-20: the node $28, the database $15.15, the load balancer about $12. The control
plane is free without HA.
