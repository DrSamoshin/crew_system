#!/usr/bin/env bash
# Merges at most one green task pull request, as a squash merge; see .github/workflows/merge.yml.
#
# A pull request is merged when it is open, not a draft, from a task/** branch of this
# repository into main, has no conflicts, and every required check of the main ruleset is
# green on its head commit. While an issue labelled deploy-blocked is open, only a pull
# request whose body says "Closes #<that issue>" is merged (only that keyword, as the task
# says; "Fixes" or "Resolves" are not recognised).
#
# Writes merged=<number> and sha=<merge commit> to $GITHUB_OUTPUT when it merged one.
set -euo pipefail

: "${REPO:?REPO is owner/name}"
out="${GITHUB_OUTPUT:-/dev/stdout}"

# Every read goes into a variable first, so a failed API call stops the run (set -e) instead
# of reading as "nothing there": the script fails closed.

# Required checks of main, from its ruleset. None configured means nothing is merged.
rules=$(gh api "repos/$REPO/rules/branches/main")
mapfile -t required < <(jq -r '[.[] | select(.type == "required_status_checks")
            | .parameters.required_status_checks[].context] | unique | .[]' <<<"$rules")
if [ ${#required[@]} -eq 0 ]; then
  echo "main has no required checks: nothing is merged"
  exit 0
fi

# Deploy freeze: open deploy-blocked issues.
blocked=$(gh api "repos/$REPO/issues?labels=deploy-blocked&state=open&per_page=100")
mapfile -t frozen < <(jq -r '.[] | select(.pull_request == null) | .number' <<<"$blocked")
if [ ${#frozen[@]} -gt 0 ]; then
  echo "deploy freeze: ${frozen[*]/#/#}"
fi

# closes_frozen <body>: the body says "Closes #<n>" for an open deploy-blocked issue.
closes_frozen() {
  local body=$1 n
  for n in "${frozen[@]}"; do
    if grep -Eiq "closes #${n}([^0-9]|$)" <<<"$body"; then
      return 0
    fi
  done
  return 1
}

# green <check-runs json> <statuses json> <context>: the latest check run with that name
# succeeded; only when there is no such check run, the commit status with that name did.
green() {
  local runs=$1 statuses=$2 ctx=$3 result
  result=$(jq -r --arg c "$ctx" '[.check_runs[] | select(.name == $c)] | sort_by(.id) | last
    | if . == null then "missing" elif .status != "completed" then "pending" else .conclusion end' \
    <<<"$runs")
  if [ "$result" != missing ]; then
    [ "$result" = success ]
    return
  fi
  result=$(jq -r --arg c "$ctx" '[.statuses[] | select(.context == $c)] | first | .state // "missing"' \
    <<<"$statuses")
  [ "$result" = success ]
}

# Oldest first. A pull request with needs-owner waits for the owner even when not a draft.
pulls=$(gh api "repos/$REPO/pulls?state=open&base=main&sort=created&direction=asc&per_page=100")
mapfile -t candidates < <(jq -r --arg repo "$REPO" '.[] | select(.draft == false
      and (.head.ref | startswith("task/"))
      and .head.repo.full_name == $repo
      and ([.labels[].name] | index("needs-owner") | not)) | .number' <<<"$pulls")

for n in "${candidates[@]}"; do
  pr=$(gh api "repos/$REPO/pulls/$n")
  if [ "$(jq -r '.mergeable' <<<"$pr")" = null ]; then
    sleep 5 # GitHub computes mergeability on request
    pr=$(gh api "repos/$REPO/pulls/$n")
  fi
  sha=$(jq -r '.head.sha' <<<"$pr")

  if [ ${#frozen[@]} -gt 0 ] && ! closes_frozen "$(jq -r '.body // ""' <<<"$pr")"; then
    echo "#$n: waits for the deploy freeze"
    continue
  fi
  if [ "$(jq -r '.mergeable' <<<"$pr")" != true ]; then
    echo "#$n: not mergeable"
    # null means GitHub has not computed it yet; false is a conflict with main.
    if [ "$(jq -r '.mergeable' <<<"$pr")" = false ]; then
      SHA="" "$(dirname "$0")/mark-failed.sh" "$n" "it conflicts with main" || true
    fi
    continue
  fi

  runs=$(gh api "repos/$REPO/commits/$sha/check-runs?per_page=100")
  statuses=$(gh api "repos/$REPO/commits/$sha/status")
  missing=()
  for ctx in "${required[@]}"; do
    green "$runs" "$statuses" "$ctx" || missing+=("$ctx")
  done
  if [ ${#missing[@]} -gt 0 ]; then
    echo "#$n: not green: ${missing[*]}"
    continue
  fi

  title=$(jq -r '.title' <<<"$pr")
  if merge=$(gh api -X PUT "repos/$REPO/pulls/$n/merge" \
      -f merge_method=squash -f sha="$sha" -f commit_title="$title (#$n)"); then
    merged_sha=$(jq -r '.sha' <<<"$merge")
    echo "#$n: merged as $merged_sha"
    {
      echo "merged=$n"
      echo "sha=$merged_sha"
    } >>"$out"
    exit 0
  fi
  echo "#$n: merge refused"
done

echo "nothing to merge"
