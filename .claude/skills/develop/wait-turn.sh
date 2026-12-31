#!/usr/bin/env bash
# Waits for a task's turn to open its pull request: one open task pull request at a time.
# Usage: wait-turn.sh <task>. Prints one word and exits: turn (0), waiting (3, call it again) or
# timeout (4, an hour has passed since the task joined the queue).
#
# The queue is the label pr-queue on the task's issue: p0 first, then the lowest number. A label
# older than 70 minutes belongs to a run that has ended and is ignored. A pull request that is a
# draft or whose task waits for the owner holds nobody up, and a deploy-blocked task waits for
# nobody: only its pull request may merge.
set -euo pipefail

R=repos/DrSamoshin/crew_system
n=$1
CALL_SECONDS=${CALL_SECONDS:-270}
end=$((SECONDS + CALL_SECONDS))

labels_of() { gh api "$R/issues/$1" --jq '.labels[].name'; }

# joined <n>: when the issue last got pr-queue, in seconds.
joined() {
  gh api --paginate "$R/issues/$1/events?per_page=100" \
    --jq '.[] | select(.event == "labeled" and .label.name == "pr-queue") | .created_at | fromdate' | tail -1 | grep . || echo 0
}

mine=$(labels_of "$n")
if grep -qx deploy-blocked <<<"$mine"; then
  echo turn
  exit 0
fi
if ! grep -qx pr-queue <<<"$mine"; then
  gh api -X POST "$R/issues/$n/labels" -f "labels[]=pr-queue" --silent
  sleep 5
fi

since=$(joined "$n")
while :; do
  if [ $(($(date +%s) - since)) -gt 3600 ]; then
    echo timeout
    exit 4
  fi

  busy=""
  for task in $(gh api "$R/pulls?state=open&base=main&per_page=100" \
    --jq '.[] | select(.draft == false) | .head.ref | select(startswith("task/")) | split("/")[1] | split("-")[0]'); do
    if ! labels_of "$task" | grep -qx needs-owner; then
      busy=$task
      break
    fi
  done

  if [ -z "$busy" ]; then
    first=""
    for task in $(gh api "$R/issues?labels=pr-queue&state=open&per_page=100" \
      --jq 'map({n: .number, p: (if ([.labels[].name] | index("p0")) then 0 else 1 end)}) | sort_by(.p, .n) | .[].n'); do
      if [ "$task" = "$n" ] || [ $(($(date +%s) - $(joined "$task"))) -le 4200 ]; then
        first=$task
        break
      fi
    done
    if [ "$first" = "$n" ]; then
      echo turn
      exit 0
    fi
  fi

  if [ "$SECONDS" -ge "$end" ]; then
    echo waiting
    exit 3
  fi
  sleep 15
done
