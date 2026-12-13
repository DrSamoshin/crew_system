---
name: cycle
description: The nightly cycle. Releases stale claims, then runs the stages in order - /plan-tasks, /develop. The scheduled cloud task runs only this skill.
---

# /cycle

The nightly cycle. Read `CLAUDE.md` first; its rules apply. `R=repos/DrSamoshin/crew_system` below.
State lives only in GitHub labels; the cycle keeps none of its own.

## 1. Release Stale Claims

An issue claimed with `status:in-progress` more than **12 hours** ago belongs to a run that has
ended. For each one:

```bash
gh api "$R/issues?labels=status:in-progress&state=open&per_page=100" --jq '.[] | {number, labels: [.labels[].name]}'
gh api "$R/issues/<n>/events?per_page=100" \
  --jq '[.[] | select(.event == "labeled" and .label.name == "status:in-progress")] | last | .created_at'
```

- **skip it** when it has `needs-owner` or an open pull request from a `task/<n>-` branch: that work
  is waiting for the owner or for CI, not abandoned
- older than 12 hours → remove `status:in-progress`; a task (not `type:docs-change`) also gets
  `status:ready` back
- otherwise leave it

## 2. Plan

Run `/plan-tasks`.

## 3. Develop

Run `/develop` until nothing is left.

## Stopping

When the subscription's usage runs out, stop where you are. The next night continues from the labels.

## Result

One report: claims released, the planner's result, the developer's result.
