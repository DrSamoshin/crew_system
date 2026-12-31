#!/usr/bin/env bash
# Says whose turn it is to open a pull request: one open task pull request at a time. Prints the
# number of the task, busy or empty. Run by CI (sweep.sh) and by a developer that has finished
# writing (.claude/skills/develop).
#
# The queue is the label pr-queue: written, pushed, waits for its pull request. p0 first, then
# whoever joined first. The label pr-turn is on the task whose pull request is being opened; one
# held for more than 30 minutes is of a run that broke off, and its task goes back to the queue. A
# pull request that is a draft or whose task waits for the owner holds nobody up.
set -euo pipefail

REPO=${REPO:-DrSamoshin/crew_system}
R=repos/$REPO
TURN_SECONDS=1800

labels_of() { gh api "$R/issues/$1" --jq '.labels[].name'; }

# since <issue> <label>: when the issue last got the label, in seconds.
since() {
  gh api --paginate "$R/issues/$1/events?per_page=100" \
    --jq ".[] | select(.event == \"labeled\" and .label.name == \"$2\") | .created_at | fromdate" |
    tail -1 | grep . || echo 0
}

for task in $(gh api "$R/pulls?state=open&base=main&per_page=100" \
  --jq '.[] | select(.draft == false) | .head.ref | select(startswith("task/")) | split("/")[1] | split("-")[0]'); do
  if ! labels_of "$task" | grep -qx needs-owner; then
    echo busy
    exit 0
  fi
done

now=$(date +%s)
for task in $(gh api "$R/issues?labels=pr-turn&state=open&per_page=100" --jq '.[].number'); do
  if [ $((now - $(since "$task" pr-turn))) -le "$TURN_SECONDS" ]; then
    echo busy
    exit 0
  fi
  labels=$(labels_of "$task")
  grep -qx pr-queue <<<"$labels" || gh api -X POST "$R/issues/$task/labels" -f "labels[]=pr-queue" --silent
  for label in pr-turn status:in-progress; do
    if grep -qx "$label" <<<"$labels"; then
      gh api -X DELETE "$R/issues/$task/labels/$label" --silent
    fi
  done
done

first=$(gh api "$R/issues?labels=pr-queue&state=open&per_page=100" --jq '.[]
    | select([.labels[].name] | (index("needs-owner") or index("status:in-progress")) | not)
    | "\(.number) \(if ([.labels[].name] | index("p0")) then 0 else 1 end)"' |
  while read -r task urgent; do
    echo "$urgent $(since "$task" pr-queue) $task"
  done | sort -n -k1,1 -k2,2 -k3,3 | head -1 | cut -d' ' -f3)
echo "${first:-empty}"
