#!/usr/bin/env bash
# Runs after a merge and its deploy; see .github/workflows/merge.yml.
#
# Closes every issue the merged pull request names with "Closes #<n>" (only that keyword, as
# in merge-green.sh), labels it status:deployed in place of status:in-review, removes `blocked`
# from each open issue it was blocking that has no open blocker left, and closes the task's
# story once all the story's tasks are closed. A merge made with the workflow's token does not
# close issues by itself.
set -euo pipefail

: "${REPO:?REPO is owner/name}"
: "${PR:?PR is the merged pull request number}"

pr=$(gh api "repos/$REPO/pulls/$PR")
closes=$(jq -r '.body // ""' <<<"$pr" | { grep -Eio 'closes #[0-9]+' || true; } | tr -dc '0-9\n' | sort -un)

# has_label <issue json> <label>
has_label() {
  jq -e --arg l "$2" '[.labels[].name] | index($l) != null' <<<"$1" >/dev/null
}

for n in $closes; do
  issue=$(gh api "repos/$REPO/issues/$n")
  if jq -e '.pull_request != null' <<<"$issue" >/dev/null; then
    continue
  fi

  for label in status:in-review status:in-progress; do
    if has_label "$issue" "$label"; then
      gh api -X DELETE "repos/$REPO/issues/$n/labels/$label" --silent
    fi
  done
  gh api -X POST "repos/$REPO/issues/$n/labels" -f "labels[]=status:deployed" --silent
  if [ "$(jq -r '.state' <<<"$issue")" = open ]; then
    gh api -X PATCH "repos/$REPO/issues/$n" -f state=closed -f state_reason=completed --silent
  fi
  echo "#$n: closed, status:deployed"

  blocking=$(gh api "repos/$REPO/issues/$n/dependencies/blocking?per_page=100")
  for m in $(jq -r '.[] | select(.state == "open") | .number' <<<"$blocking"); do
    dependent=$(gh api "repos/$REPO/issues/$m")
    has_label "$dependent" blocked || continue
    blockers=$(gh api "repos/$REPO/issues/$m/dependencies/blocked_by?per_page=100")
    if [ "$(jq '[.[] | select(.state == "open")] | length' <<<"$blockers")" -eq 0 ]; then
      gh api -X DELETE "repos/$REPO/issues/$m/labels/blocked" --silent
      echo "#$m: unblocked"
    fi
  done

  # The story closes with its last task; a task with no parent story has nothing more to do.
  story=$(gh api "repos/$REPO/issues/$n/parent" 2>/dev/null) || continue
  s=$(jq -r '.number' <<<"$story")
  [ "$(jq -r '.state' <<<"$story")" = open ] || continue
  has_label "$story" type:story || continue
  subs=$(gh api "repos/$REPO/issues/$s/sub_issues?per_page=100")
  if [ "$(jq '[.[] | select(.state == "open")] | length' <<<"$subs")" -eq 0 ]; then
    if has_label "$story" status:ready; then
      gh api -X DELETE "repos/$REPO/issues/$s/labels/status:ready" --silent
    fi
    gh api -X POST "repos/$REPO/issues/$s/labels" -f "labels[]=status:deployed" --silent
    gh api -X PATCH "repos/$REPO/issues/$s" -f state=closed -f state_reason=completed --silent
    echo "#$s: story closed, its last task #$n"
  fi
done
