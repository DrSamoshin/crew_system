#!/usr/bin/env bash
# Deploys a merged commit to production; see .github/workflows/merge.yml and
# docs/deployment.md#after-merge.
#
# 1. Commits image.tag: main-<sha> to values-prod.yaml on the default branch of
#    crew_system_infra, with the SSH deploy key that can write to that repository only. No
#    other file is changed; CI has no access to the cluster, ArgoCD rolls the tag out.
# 2. Polls $PRODUCTION_URL/v1/version until it reports the sha, for about ten minutes.
# 3. Read-only checks against production: /health/live, /health/ready, /v1/version, and the
#    public endpoints that need no sign-in (/v1/auth/providers, the web at /). No request
#    carries a credential or touches data.
#
# Any failure or the timeout exits non-zero, so the task is not closed and the workflow
# freezes deploys; a failure after the tag commit is also rolled back
# (.github/scripts/rollback.sh).
#
# Writes tag_commit=<commit in crew_system_infra> to $GITHUB_OUTPUT as soon as the tag commit
# is pushed, so a failure after it can be rolled back; a failure before it writes nothing.
set -euo pipefail

: "${SHA:?SHA is the merged commit}"
: "${PRODUCTION_URL:?PRODUCTION_URL is the production address}"
: "${INFRA_DEPLOY_KEY:?INFRA_DEPLOY_KEY is the deploy key of crew_system_infra}"

INFRA_REPO="git@github.com:DrSamoshin/crew_system_infra.git"
out="${GITHUB_OUTPUT:-/dev/stdout}"
TAG="main-$SHA"
URL="${PRODUCTION_URL%/}"
WAIT_SECONDS=600
POLL_SECONDS=15

# --- 1. The tag commit -------------------------------------------------------------------

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
install -m 600 /dev/null "$work/key"
printf '%s\n' "$INFRA_DEPLOY_KEY" >"$work/key"
# GitHub's published SSH host key, pinned: the deploy key is never offered to another host.
# https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/githubs-ssh-key-fingerprints
echo "github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl" >"$work/known_hosts"
export GIT_SSH_COMMAND="ssh -i $work/key -o IdentitiesOnly=yes -o UserKnownHostsFile=$work/known_hosts -o StrictHostKeyChecking=yes"

git clone --quiet --depth 1 "$INFRA_REPO" "$work/infra"
cd "$work/infra"
git config user.name "github-actions[bot]"
git config user.email "41898099+github-actions[bot]@users.noreply.github.com"
branch=$(git rev-parse --abbrev-ref HEAD)

mapfile -t found < <(git ls-files | grep -E '(^|/)values-prod\.yaml$' || true)
if [ ${#found[@]} -ne 1 ]; then
  echo "::error::expected exactly one values-prod.yaml in crew_system_infra, found ${#found[@]}"
  exit 1
fi
values=${found[0]}

# The owner may push to crew_system_infra meanwhile: a rejected push is retried on top of it.
pushed=""
for attempt in 1 2 3; do
  if [ "$attempt" -gt 1 ]; then
    git fetch --quiet --depth 1 origin "$branch"
    git reset --quiet --hard "origin/$branch"
  fi
  # Only the value on the image.tag line is replaced, in place: `yq -i` rewrites the whole file
  # and drops its blank lines, which the check below refuses (#498). yq finds the line.
  line=$(yq '.image.tag | line' "$values")
  if [ "$line" -lt 1 ]; then
    echo "::error::$values has no image.tag line to write"
    exit 1
  fi
  sed -i -E "${line}s/^([[:space:]]*tag:[[:space:]]*)[^[:space:]#]+/\\1${TAG}/" "$values"
  if [ "$(yq '.image.tag' "$values")" != "$TAG" ]; then
    echo "::error::could not write image.tag $TAG to line $line of $values"
    git diff
    exit 1
  fi
  changed=$(git status --porcelain)
  # Already there (a re-run of the same merge): nothing to commit, the wait below decides.
  if [ -z "$changed" ]; then
    echo "$values already has image.tag $TAG"
    # A re-run: the earlier run's tag commit, possibly under later commits of the owner, is
    # the one a failure below rolls back.
    git fetch --quiet --deepen 100 origin "$branch" || true
    earlier=$(git log --format='%H%x09%s' | awk -F '\t' -v s="deploy: crew-system $TAG" \
      '!found && $2 == s { print $1; found = 1 }')
    if [ -n "$earlier" ]; then
      echo "tag_commit=$earlier" >>"$out"
    else
      echo "::warning::no tag commit for $TAG found: a failure below rolls nothing back"
    fi
    pushed=yes
    break
  fi
  if [ "$changed" != " M $values" ] || [ "$(git diff --numstat)" != "$(printf '1\t1\t%s' "$values")" ]; then
    echo "::error::the tag commit would change more than the image.tag line of $values:"
    git status --porcelain
    git diff
    exit 1
  fi
  git commit --quiet -am "deploy: crew-system $TAG"
  if git push --quiet origin "HEAD:$branch"; then
    pushed=yes
    echo "crew_system_infra: image.tag $TAG in $(git rev-parse HEAD)"
    echo "tag_commit=$(git rev-parse HEAD)" >>"$out"
    break
  fi
  echo "push rejected (attempt $attempt), retrying on top of $branch"
done
if [ -z "$pushed" ]; then
  echo "::error::could not push the tag commit to crew_system_infra"
  exit 1
fi
cd - >/dev/null

# --- 2. Wait for the new sha -------------------------------------------------------------

running_sha() {
  curl -fsS --max-time 10 "$URL/v1/version" 2>/dev/null | jq -r '.sha // empty' 2>/dev/null || true
}

deadline=$((SECONDS + WAIT_SECONDS))
current=""
while :; do
  current=$(running_sha)
  [ "$current" = "$SHA" ] && break
  if [ "$SECONDS" -ge "$deadline" ]; then
    echo "::error::production still reports '${current:-nothing}' after ${WAIT_SECONDS}s, not $SHA"
    exit 1
  fi
  sleep "$POLL_SECONDS"
done
echo "production reports $SHA"

# --- 3. Read-only checks -----------------------------------------------------------------

failed=0
for path in /health/live /health/ready /v1/version /v1/auth/providers /; do
  code=$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 "$URL$path" || echo 000)
  if [ "$code" = 200 ]; then
    echo "ok   $path"
  else
    echo "::error::$path answered $code"
    failed=1
  fi
done
if [ "$(running_sha)" != "$SHA" ]; then
  echo "::error::/v1/version no longer reports $SHA"
  failed=1
fi
exit "$failed"
