#!/usr/bin/env bash
# Rolls a failed deploy back; see .github/workflows/merge.yml and docs/deployment.md#after-merge.
#
# 1. Reverts the tag commit TAG_COMMIT in crew_system_infra with a revert commit, pushed with
#    the SSH deploy key that can write to that repository only, so ArgoCD returns the previous
#    image. Nothing else in crew_system_infra is touched, and the faulty commit on main of
#    crew_system is not reverted: the fix goes forward (docs/deployment.md#deploy-freeze).
# 2. Reads the previous tag main-<sha> from values-prod.yaml after the revert and polls
#    $PRODUCTION_URL/v1/version until it reports that sha, for about ten minutes.
#
# Writes to $GITHUB_OUTPUT, for the deploy-blocked issue:
#   reverted=yes|no         the revert commit was pushed
#   previous_sha=<sha>      the sha the revert returns to, when values-prod.yaml names one
#   restored=yes|no         production reported previous_sha within the wait
# Exits non-zero when the rollback did not complete; the issue is opened either way.
set -euo pipefail

: "${TAG_COMMIT:?TAG_COMMIT is the tag commit in crew_system_infra}"
: "${PRODUCTION_URL:?PRODUCTION_URL is the production address}"
: "${INFRA_DEPLOY_KEY:?INFRA_DEPLOY_KEY is the deploy key of crew_system_infra}"

INFRA_REPO="git@github.com:DrSamoshin/crew_system_infra.git"
URL="${PRODUCTION_URL%/}"
WAIT_SECONDS=600
POLL_SECONDS=15
out="${GITHUB_OUTPUT:-/dev/stdout}"

reverted=no
previous_sha=""
restored=no
work=$(mktemp -d)
finish() {
  rm -rf "$work"
  {
    echo "reverted=$reverted"
    echo "previous_sha=$previous_sha"
    echo "restored=$restored"
  } >>"$out"
}
trap finish EXIT

# --- 1. The revert commit ----------------------------------------------------------------

install -m 600 /dev/null "$work/key"
printf '%s\n' "$INFRA_DEPLOY_KEY" >"$work/key"
# GitHub's published SSH host key, pinned, as in deploy.sh.
echo "github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl" >"$work/known_hosts"
export GIT_SSH_COMMAND="ssh -i $work/key -o IdentitiesOnly=yes -o UserKnownHostsFile=$work/known_hosts -o StrictHostKeyChecking=yes"

# The full history: the tag commit may no longer be on top if the owner pushed meanwhile.
git clone --quiet "$INFRA_REPO" "$work/infra"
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

pushed=""
for attempt in 1 2 3; do
  if [ "$attempt" -gt 1 ]; then
    git fetch --quiet origin "$branch"
    git reset --quiet --hard "origin/$branch"
  fi
  if ! git merge-base --is-ancestor "$TAG_COMMIT" HEAD; then
    echo "::error::$TAG_COMMIT is not on $branch of crew_system_infra"
    exit 1
  fi
  if [ "$(git diff --name-only "$TAG_COMMIT^" "$TAG_COMMIT")" != "$values" ]; then
    echo "::error::$TAG_COMMIT changes more than $values: it is not a tag commit"
    exit 1
  fi
  if ! git revert --no-edit "$TAG_COMMIT"; then
    git revert --abort || true
    echo "::error::the revert of $TAG_COMMIT conflicts with later changes to $values"
    exit 1
  fi
  if git push --quiet origin "HEAD:$branch"; then
    pushed=yes
    echo "crew_system_infra: reverted $TAG_COMMIT in $(git rev-parse HEAD)"
    break
  fi
  echo "push rejected (attempt $attempt), retrying on top of $branch"
done
if [ -z "$pushed" ]; then
  echo "::error::could not push the revert to crew_system_infra"
  exit 1
fi
reverted=yes

previous_tag=$(yq '.image.tag // ""' "$values")
cd - >/dev/null
if [[ ! "$previous_tag" =~ ^main-([0-9a-f]{40})$ ]]; then
  echo "::error::after the revert image.tag is '$previous_tag', not main-<sha>: no sha to wait for"
  exit 1
fi
previous_sha=${BASH_REMATCH[1]}

# --- 2. Wait for the previous sha --------------------------------------------------------

deadline=$((SECONDS + WAIT_SECONDS))
current=""
while :; do
  current=$(curl -fsS --max-time 10 "$URL/v1/version" 2>/dev/null | jq -r '.sha // empty' 2>/dev/null || true)
  [ "$current" = "$previous_sha" ] && break
  if [ "$SECONDS" -ge "$deadline" ]; then
    echo "::error::production still reports '${current:-nothing}' after ${WAIT_SECONDS}s, not $previous_sha"
    exit 1
  fi
  sleep "$POLL_SECONDS"
done
echo "production reports $previous_sha again"
restored=yes
