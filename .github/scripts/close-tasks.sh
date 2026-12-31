#!/usr/bin/env bash
# Moves the tasks a merged pull request names with "Closes #<n>" (only that keyword, as in
# merge-green.sh); see .github/workflows/merge.yml. A merge made with the workflow's token does
# not close issues by itself. STAGE says when it runs:
#
# - merged: right after the merge, before the deploy. Closes the task and starts what waited for
#   it: an open issue it was blocking with no open blocker left loses `blocked`, and a planned one
#   (status:planned) becomes status:ready, which starts a developer. An issue labelled
#   deploy-blocked is left alone: only a healthy deploy lifts the freeze.
# - deployed: after a healthy deploy. Labels the task status:deployed, closes a deploy-blocked
#   issue, and closes the story once all its tasks are closed.
set -euo pipefail

: "${REPO:?REPO is owner/name}"
: "${PR:?PR is the merged pull request number}"
: "${STAGE:?STAGE is merged or deployed}"

pr=$(gh api "repos/$REPO/pulls/$PR")
closes=$(jq -r '.body // ""' <<<"$pr" | { grep -Eio 'closes #[0-9]+' || true; } | tr -dc '0-9\n' | sort -un)

# has_label <issue json> <label>
has_label() {
  jq -e --arg l "$2" '[.labels[].name] | index($l) != null' <<<"$1" >/dev/null
}

# drop_labels <issue json> <label>...
drop_labels() {
  local issue=$1 label
  shift
  for label in "$@"; do
    if has_label "$issue" "$label"; then
      gh api -X DELETE "repos/$REPO/issues/$(jq -r '.number' <<<"$issue")/labels/$label" --silent
    fi
  done
}

close_issue() {
  if [ "$(jq -r '.state' <<<"$1")" = open ]; then
    gh api -X PATCH "repos/$REPO/issues/$(jq -r '.number' <<<"$1")" \
      -f state=closed -f state_reason=completed --silent
  fi
}

# unblock <n>: frees the open issues that waited only for issue n.
unblock() {
  local blocking m dependent blockers
  blocking=$(gh api "repos/$REPO/issues/$1/dependencies/blocking?per_page=100")
  for m in $(jq -r '.[] | select(.state == "open") | .number' <<<"$blocking"); do
    dependent=$(gh api "repos/$REPO/issues/$m")
    has_label "$dependent" blocked || continue
    blockers=$(gh api "repos/$REPO/issues/$m/dependencies/blocked_by?per_page=100")
    [ "$(jq '[.[] | select(.state == "open")] | length' <<<"$blockers")" -eq 0 ] || continue
    drop_labels "$dependent" blocked
    # Added last: status:ready starts a developer, who must find the issue free.
    if has_label "$dependent" status:planned || has_label "$dependent" status:ready; then
      drop_labels "$dependent" status:planned status:ready
      gh api -X POST "repos/$REPO/issues/$m/labels" -f "labels[]=status:ready" --silent
      echo "#$m: ready"
    else
      echo "#$m: unblocked"
    fi
  done
}

for n in $closes; do
  issue=$(gh api "repos/$REPO/issues/$n")
  if jq -e '.pull_request != null' <<<"$issue" >/dev/null; then
    continue
  fi

  if [ "$STAGE" = merged ]; then
    has_label "$issue" deploy-blocked && continue
    drop_labels "$issue" status:in-review status:in-progress ci-failed pr-queue pr-turn
    close_issue "$issue"
    echo "#$n: closed"
    unblock "$n"
    continue
  fi

  drop_labels "$issue" status:in-review status:in-progress ci-failed pr-queue pr-turn
  gh api -X POST "repos/$REPO/issues/$n/labels" -f "labels[]=status:deployed" --silent
  close_issue "$issue"
  echo "#$n: status:deployed"
  unblock "$n"

  # The story closes with its last task; a task with no parent story has nothing more to do.
  story=$(gh api "repos/$REPO/issues/$n/parent" 2>/dev/null) || continue
  s=$(jq -r '.number' <<<"$story")
  [ "$(jq -r '.state' <<<"$story")" = open ] || continue
  has_label "$story" type:story || continue
  subs=$(gh api "repos/$REPO/issues/$s/sub_issues?per_page=100")
  if [ "$(jq '[.[] | select(.state == "open")] | length' <<<"$subs")" -eq 0 ]; then
    drop_labels "$story" status:ready
    gh api -X POST "repos/$REPO/issues/$s/labels" -f "labels[]=status:deployed" --silent
    close_issue "$story"
    echo "#$s: story closed, its last task #$n"
  fi
done
