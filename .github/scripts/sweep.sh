#!/usr/bin/env bash
# Keeps the developers going; see .github/workflows/merge.yml. Runs after every merge and every half
# an hour. Plain code, no Claude: a label it adds starts a developer.
#
# 1. Starts again what no event started: status:ready, ci-failed or pr-turn that nobody has taken
#    for ten minutes is removed and added. An event was lost on 2026-12-31, and the queue stood.
# 2. When no pull request is open and somebody waits, the first of the queue gets pr-turn.
set -euo pipefail

: "${REPO:?REPO is owner/name}"
export REPO
R=repos/$REPO
LOST_SECONDS=600
now=$(date +%s)

for label in status:ready ci-failed pr-turn; do
  for n in $(gh api "$R/issues?labels=$label&state=open&per_page=100" --jq '.[]
      | select(.pull_request == null)
      | select([.labels[].name] | (index("status:in-progress") or index("needs-owner")
          or index("blocked") or index("type:story")) | not) | .number'); do
    at=$(gh api --paginate "$R/issues/$n/events?per_page=100" \
      --jq ".[] | select(.event == \"labeled\" and .label.name == \"$label\") | .created_at | fromdate" | tail -1)
    [ $((now - ${at:-now})) -gt "$LOST_SECONDS" ] || continue
    gh api -X DELETE "$R/issues/$n/labels/$label" --silent
    gh api -X POST "$R/issues/$n/labels" -f "labels[]=$label" --silent
    echo "#$n: $label again, nobody took it"
  done
done

next=$("$(dirname "$0")/next-pr.sh")
case "$next" in
  busy | empty) echo "queue: $next" ;;
  *)
    gh api -X POST "$R/issues/$next/labels" -f "labels[]=pr-turn" --silent
    echo "#$next: opens the next pull request"
    ;;
esac
