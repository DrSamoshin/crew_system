---
name: develop
description: Developer. Works through approved tasks one by one - reads the documentation, writes code and tests, passes the reviewer subagent, pushes a branch and opens a pull request with the agent-review check run. Runs nothing; CI builds and tests. Use in the nightly cloud run (/cycle) or locally.
---

# /develop

Implement approved tasks. Read `CLAUDE.md` first; its rules apply.
`R=repos/DrSamoshin/crew_system` below.

## Principle

**You run nothing.** No build, no tests, no generators, no `make`, `go`, `npm` or `docker`. You write
code and tests by the documentation and the rules, and pass the `reviewer` subagent. CI builds, tests
and raises the database once the branch is on GitHub. Review and tests are independent.

**The documentation comes first.** The task and the reviewer are read against `docs/`, never the other
way round.

Code is written against the sources the build generates from: a new endpoint starts in
`api/openapi.yaml`, a new query in `backend/queries/*.sql`, and the code calls what `oapi-codegen` and
`sqlc` generate from them. Generated code is not committed.

## 1. Update the Repository

```bash
git fetch origin && git switch main && git pull --ff-only origin main
```

If the working tree has local changes or the pull fails, stop and report; do not stash or reset.

## 2. Pick the Work

Take one item at a time, in this order, until nothing is left:

1. **Answered questions** — draft pull requests of yours whose task has `needs-owner` and a comment
   from the owner after your question. Continue on the same branch (section 5, then 6).
2. **Failed CI** — open pull requests from `task/` branches whose latest commit has a failed check run:

   ```bash
   gh api "$R/pulls?state=open&per_page=100" --jq '.[] | select(.head.ref | startswith("task/")) | {number, sha: .head.sha, draft}'
   gh api "$R/commits/<sha>/check-runs" --jq '.check_runs[] | {name, conclusion}'
   ```

   Read the failed job's log (`gh api "$R/actions/jobs/<job_id>/logs"`), fix on the same branch, and
   send only the fix to the reviewer.
3. **`p0` tasks**, then **`p1`**, then other ready tasks:

   ```bash
   gh api "$R/issues?labels=status:ready&state=open&per_page=100" \
     --jq '.[] | select(.pull_request == null) | {number, title, labels: [.labels[].name]}'
   ```

   Skip a task with `blocked` or with any open blocker
   (`gh api "$R/issues/<n>/dependencies/blocked_by"`).

## 3. Claim

Add `status:in-progress`, remove `status:ready`. A task that already has `status:in-progress` belongs to
another run: skip it.

```bash
gh api -X POST "$R/issues/<n>/labels" -f "labels[]=status:in-progress"
gh api -X DELETE "$R/issues/<n>/labels/status:ready"
git switch -c task/<n>-<short-name> origin/main
```

## 4. Read and Write

1. **Read** the task, its story (parent issue), every documentation page it links — in full — and the
   migration plan issue if any.
2. **Write tests** from the acceptance criteria, then the code.
3. **The feature's logic sits behind its flag** (`CLAUDE.md`, Feature Flags).
4. **Stay inside the task**: no unrelated files, no dependency the documentation does not name, no
   changes to CI or `docs/`.
5. **A question you cannot answer from `docs/`**, or a change on the escalation list: go to 6b.

## 5. Review

Call the `reviewer` subagent with the task number and the branch.

- **Approved** → 6a.
- **Changes needed** — for each blocking remark:
  - you agree: fix it;
  - it contradicts the documentation or a rule: do not follow it; write an answer with a link to the
    page or rule.

  Call the reviewer again with your answers. **At most two rounds.** Still not approved → 6b.
- **Question for the owner** → 6b.

## 6. Finish

Commit with the task in the message: `<type>: <short description> (#<n>)`.

### 6a. Approved

```bash
git push -u origin task/<n>-<short-name>
gh api -X POST "$R/pulls" -f title="<task title>" -f head="task/<n>-<short-name>" -f base=main \
  -f body="Closes #<n>

<the reviewer's report, verbatim>"
gh api -X POST "$R/check-runs" -f name=agent-review -f head_sha="$(git rev-parse HEAD)" \
  -f status=completed -f conclusion=success \
  -f "output[title]=Approved by the reviewer" -f "output[summary]=<the reviewer's report>"
gh api -X POST "$R/issues/<n>/labels" -f "labels[]=status:in-review"
gh api -X DELETE "$R/issues/<n>/labels/status:in-progress"
```

**If creating the check run fails**, stop and report the error: the check run is how the merge rule
knows the reviewer approved, and its fallback is the owner's decision.

Every later push to the branch needs a new review and a new check run on the new commit.

### 6b. Open Question

Push, open the pull request with `-F draft=true` and **no** check run. Its body holds the reviewer's
report and, after two rounds, your answers. Ask in the task with `needs-owner`, in the format of
`CLAUDE.md` (Questions). A disagreement left after two rounds means the documentation allows two
readings: say which pages, and both readings. Then take the next item.

## Rules

- Run nothing; CI runs everything.
- One task, one branch, one pull request.
- Never create `agent-review` without the reviewer's approval in this run, and always publish its
  report.
- Never edit `docs/`, never set `status:ready`, never merge.

## Result

Report: pull requests opened (with numbers), drafts with questions, CI failures fixed, what is left.
