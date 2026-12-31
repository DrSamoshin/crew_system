#!/usr/bin/env bash
# Hands a pull request that cannot merge back to a developer: labels its task ci-failed, which
# starts a run that repairs it (.claude/skills/develop). Called when the checks of a pull request
# fail and when it conflicts with main; see .github/workflows/merge.yml.
#
# Usage: mark-failed.sh <pull request> <reason>. SHA, when set, is the commit the checks ran on:
# a result for a commit that is no longer the head is ignored.
#
# After three repairs the task gets needs-owner instead. A draft, a task that waits for the owner
# and one somebody already works on are left alone.
set -euo pipefail

: "${REPO:?REPO is owner/name}"
pr=$(gh api "repos/$REPO/pulls/$1")
reason=$2
MAX_REPAIRS=3

[ "$(jq -r '.state' <<<"$pr")" = open ] || exit 0
[ "$(jq -r '.draft' <<<"$pr")" = false ] || exit 0
if [ -n "${SHA:-}" ] && [ "$(jq -r '.head.sha' <<<"$pr")" != "$SHA" ]; then
  echo "#$1: the checks are of an older commit"
  exit 0
fi

n=$(jq -r '.head.ref' <<<"$pr" | sed -n 's|^task/\([0-9][0-9]*\)-.*|\1|p')
if [ -z "$n" ]; then
  echo "#$1: not a task branch"
  exit 0
fi

labels=$(gh api "repos/$REPO/issues/$n" --jq '.labels[].name')
for skip in needs-owner ci-failed status:in-progress; do
  if grep -qx "$skip" <<<"$labels"; then
    echo "#$n: $skip"
    exit 0
  fi
done

# A repair begins when its developer takes the label off; CI takes it off only to add it again
# (sweep.sh). Counted over all pages: every page prints its own events.
events=$(gh api --paginate "repos/$REPO/issues/$n/events?per_page=100" \
  --jq '.[] | select(.event == "unlabeled" and .label.name == "ci-failed"
    and .actor.login != "github-actions[bot]") | .id')
repairs=$(grep -c . <<<"$events" || true)

if [ "$repairs" -ge "$MAX_REPAIRS" ]; then
  gh api -X POST "repos/$REPO/issues/$n/comments" --silent \
    -f body="**CI** — #$1 still cannot merge after $repairs repairs: $reason. It waits for the owner."
  gh api -X POST "repos/$REPO/issues/$n/labels" -f "labels[]=needs-owner" --silent
  echo "#$n: needs-owner after $repairs repairs"
  exit 0
fi

gh api -X POST "repos/$REPO/issues/$n/labels" -f "labels[]=ci-failed" --silent
echo "#$n: ci-failed ($reason)"
