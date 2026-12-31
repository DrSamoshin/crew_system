#!/usr/bin/env bash
# Waits for a task's turn to open its pull request: one open task pull request at a time.
# Usage: wait-turn.sh <task>. Prints one word and exits: turn (0), waiting (3, call it again) or
# timeout (4, three hours have passed since the task joined the queue).
#
# The queue is the label pr-queue on the task's issue: p0 first, then whoever joined first. Each
# waiting run keeps a comment on its issue with when it joined and when it was last seen; one not
# seen for 15 minutes belongs to a run that has ended and is ignored. A pull request that is a
# draft or whose task waits for the owner holds nobody up, and a deploy-blocked task waits for
# nobody: only its pull request may merge.
set -euo pipefail

R=repos/DrSamoshin/crew_system
n=$1
CALL_SECONDS=${CALL_SECONDS:-270}
WAIT_SECONDS=10800
SEEN_SECONDS=900
end=$((SECONDS + CALL_SECONDS))

labels_of() { gh api "$R/issues/$1" --jq '.labels[].name'; }

# ticket <n>: "<comment id> <joined> <seen>" of the issue's last ticket, or nothing.
ticket() {
  gh api --paginate "$R/issues/$1/comments?per_page=100" \
    --jq '.[] | select(.body | startswith("<!-- pr-queue ")) | "\(.id) \(.body | capture("joined=(?<j>[0-9]+) seen=(?<s>[0-9]+)") | "\(.j) \(.s)")"' | tail -1
}

body() {
  printf '<!-- pr-queue joined=%s seen=%s -->\n**Developer** — written, waits for its turn to open the pull request.' "$1" "$2"
}

# leave <comment id>: takes the ticket away, so the queue leaves no trace.
leave() { gh api -X DELETE "$R/issues/comments/$1" --silent || true; }

mine=$(labels_of "$n")
if grep -qx deploy-blocked <<<"$mine"; then
  echo turn
  exit 0
fi

now=$(date +%s)
read -r id joined seen <<<"$(ticket "$n")" || true
# A ticket nobody has kept is of an earlier run: this one joins anew.
if [ -n "${id:-}" ] && [ $((now - seen)) -gt "$SEEN_SECONDS" ]; then
  leave "$id"
  id=""
fi
if [ -z "${id:-}" ]; then
  joined=$now
  id=$(gh api "$R/issues/$n/comments" -f body="$(body "$joined" "$now")" --jq .id)
fi
grep -qx pr-queue <<<"$mine" || gh api -X POST "$R/issues/$n/labels" -f "labels[]=pr-queue" --silent

while :; do
  now=$(date +%s)
  if [ $((now - joined)) -gt "$WAIT_SECONDS" ]; then
    leave "$id"
    echo timeout
    exit 4
  fi
  gh api -X PATCH "$R/issues/comments/$id" -f body="$(body "$joined" "$now")" --silent

  busy=""
  for task in $(gh api "$R/pulls?state=open&base=main&per_page=100" \
    --jq '.[] | select(.draft == false) | .head.ref | select(startswith("task/")) | split("/")[1] | split("-")[0]'); do
    if ! labels_of "$task" | grep -qx needs-owner; then
      busy=$task
      break
    fi
  done

  if [ -z "$busy" ]; then
    first=$(gh api "$R/issues?labels=pr-queue&state=open&per_page=100" \
      --jq '.[] | "\(.number) \(if ([.labels[].name] | index("p0")) then 0 else 1 end)"' |
      while read -r task urgent; do
        read -r _ j s <<<"$(ticket "$task")" || true
        [ -n "${s:-}" ] && [ $((now - s)) -le "$SEEN_SECONDS" ] && echo "$urgent $j $task"
        s=""
      done | sort -n -k1,1 -k2,2 -k3,3 | head -1 | cut -d' ' -f3) || true
    if [ "$first" = "$n" ]; then
      leave "$id"
      echo turn
      exit 0
    fi
  fi

  if [ "$SECONDS" -ge "$end" ]; then
    echo waiting
    exit 3
  fi
  sleep 20
done
