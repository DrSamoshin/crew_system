---
name: cycle
description: The nightly safety net. Developers and the planner are started by GitHub events; this run plans what no event picked up and starts again what was lost. The scheduled nightly task runs only this skill.
---

# /cycle

The nightly safety net. Read `CLAUDE.md` first; its rules apply. `R=repos/DrSamoshin/crew_system` below.
State lives only in GitHub labels; the cycle keeps none of its own. **It writes no code and does not run
`/develop`**: a label it sets starts a developer.

`status:ready` and `ci-failed` start a run only at the moment they are added. To start one again, remove the
label and add it:

```bash
restart() { gh api -X DELETE "$R/issues/$1/labels/$2" --silent; gh api -X POST "$R/issues/$1/labels" -f "labels[]=$2" --silent; }
labeled_at() { gh api --paginate "$R/issues/$1/events?per_page=100" \
  --jq ".[] | select(.event == \"labeled\" and .label.name == \"$2\") | .created_at" | tail -1; }
```

## 1. Plan

Run `/plan-tasks`.

## 2. Release Stale Claims

An issue with `status:in-progress` for more than **3 hours** belongs to a run that has ended: one run does one
task and waits for nothing. Skip it when it has `needs-owner`. Otherwise remove `status:in-progress`, then:

- a `type:docs-change` issue → nothing more, `/plan-tasks` takes it; run that again
- its pull request is open and not a draft → add `ci-failed` when a check failed or it conflicts with `main`,
  otherwise `status:in-review`
- it has `pr-queue` → nothing more: it is written, and CI wakes a developer for its pull request
- otherwise → add `status:ready`

## 3. Free What Is Planned

A task with `status:planned` and no open blocker (`gh api "$R/issues/<n>/dependencies/blocked_by"`) → remove
`blocked` and `status:planned`, then add `status:ready`.

## 4. Start What Was Lost

CI does the same every half an hour (`sweep.sh`); here it is the last net. Longer than an hour, without `status:in-progress` and `needs-owner`:

- `status:ready`, not a story, no open blocker → `restart <n> status:ready`
- `ci-failed` → `restart <n> ci-failed`
- `status:in-review` with an open pull request that is not a draft, whose checks failed or which conflicts with
  `main` → remove `status:in-review`, add `ci-failed`

Before any restart, look at the task's comments: when two runs already ended without a result, add `needs-owner`
with what happened instead.

## Result

One report: the planner's result; claims released, tasks freed and restarted, each with its number and why.
