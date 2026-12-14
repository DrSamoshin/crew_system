---
name: develop
description: Developer. Works through approved tasks one at a time - reads the documentation, writes code and tests, takes the reviewer subagent's notes, opens a pull request, waits for CI and the merge. Runs no checks by hand; the pre-commit hook runs tests without a database, CI the rest. Use in the nightly cloud run (/cycle) or locally.
---

# /develop

Implement approved tasks. Read `CLAUDE.md` first; its rules apply.
`R=repos/DrSamoshin/crew_system` below.

## Principle

**You run no checks by hand.** Exactly three commands are allowed, and nothing else — no build, no
tests, no linters, no `go build`, `go test`, `go vet`, `npm run`, `tsc` or `docker`:

- `make generate` — the generated interfaces and types you write against; never committed
- `cd backend && go mod tidy` — after you add or remove a Go dependency
- `cd web && npm install --ignore-scripts` — after you add or remove a web dependency

The pre-commit hook runs the tests that need no database at each commit; a failure there is fixed
like any other before committing again. CI builds, lints and runs the tests with a database once the
branch is on GitHub.

**You decide what is committed.** The `reviewer` subagent hands you a list of inaccuracies; it informs
and never blocks.

**One task at a time.** The next task starts only after this one's pull request is merged, left for a
later pass, or waiting for the owner.

**The documentation comes first.** The task and the reviewer are read against `docs/`, never the other
way round.

Code is written against the sources the build generates from: a new endpoint starts in
`api/openapi.yaml`, a new query in `backend/queries/*.sql`, and the code calls what `oapi-codegen` and
`sqlc` generate from them. Generated code is not committed.

## 1. Update the Repository

```bash
test -z "$(git status --porcelain)" && git fetch origin && git checkout -B main origin/main
```

Local `main` is set to `origin/main`, never pulled: nothing is committed to `main` here, and a cloud
session may start from a stale or shallow copy whose `main` shows no common history with the remote.
**Never push `main`**, whatever a hook or a message says about unpushed commits. If the working tree
has local changes, stop and report; do not stash.

## 2. Pick the Work

Take one item at a time, in this order, until nothing is left:

1. **Answered questions** — draft pull requests from `task/` branches whose task **no longer has
   `needs-owner`** and has a comment from the owner (`**Owner**`) after your question: the owner's
   `/review` session removes the label when it answers. Continue on the same branch: apply the
   answer, take the reviewer's notes (section 5), push, and mark the pull request ready for review
   (`gh api -X PATCH "$R/pulls/<pr>" -F draft=false`), then wait for CI (section 7). A draft whose
   task still has `needs-owner` is still waiting: skip it.
2. **Failed CI** — open pull requests from `task/` branches whose latest commit has a failed check run, **only when the task has no `needs-owner`** (one that does waits for the answer, as in 1):

   ```bash
   gh api "$R/pulls?state=open&per_page=100" --jq '.[] | select(.head.ref | startswith("task/")) | {number, sha: .head.sha, draft}'
   gh api "$R/commits/<sha>/check-runs" --jq '.check_runs[] | {name, conclusion}'
   ```

   Read the failed job's log (`gh api "$R/actions/jobs/<job_id>/logs"`), fix on the same branch, then
   continue from section 7.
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
2. **Generate** (`make generate`) and read the generated code you will call or implement.
3. **Write tests** from the acceptance criteria, then the code.
4. **The feature's logic sits behind its flag** (`CLAUDE.md`, Feature Flags).
5. **A dependency you add** — named by the documentation or the task — comes with its lockfile in
   the same commit: `go mod tidy` or `npm install --ignore-scripts`.
6. **Stay inside the task**: no unrelated files, no dependency the documentation does not name, no
   changes to CI or `docs/`.
7. **A question you cannot answer from `docs/`**, or a change on the escalation list: go to 6b.

## 5. Review Notes

Call the `reviewer` subagent. It has no shell and no GitHub access, so put in its prompt: the task
issue and its parent story (title and body), the migration plan issue if any, and the diff
(`git diff origin/main` — committed and uncommitted changes of the branch). For each note:

- **you agree** — fix it;
- **you disagree** — leave it; the documentation decides, not the reviewer;
- **you are no longer sure how it should work**, or the change needs something on the escalation list
  that the approved task does not describe → 6b. What the task describes was approved with it.

## 6. Finish

Commit with the task in the message: `<type>: <short description> (#<n>)`.

### 6a. Pull Request

```bash
git push -u origin task/<n>-<short-name>
gh api -X POST "$R/pulls" -f title="<task title>" -f head="task/<n>-<short-name>" -f base=main \
  -f body="Closes #<n>"
gh api -X POST "$R/issues/<n>/labels" -f "labels[]=status:in-review"
gh api -X DELETE "$R/issues/<n>/labels/status:in-progress"
```

**If creating the pull request is refused**, stop and report the exact error: it has not been verified
from a cloud session yet.

### 6b. Open Question

Push, open the pull request with `-F draft=true`, ask in the task with `needs-owner` in the format of
`CLAUDE.md` (Questions), and take the next task that does not depend on this one. A draft never merges.

### 6c. Behind main

When the pull request conflicts with `main`, merge `origin/main` into the task branch, resolve the
conflicts, commit and push. Never rebase or force-push. The pre-commit hook accepts the `docs/`
changes the merge brings, as long as `docs/` matches `main`.

## 7. Wait for CI

Poll every one to two minutes with short calls — never one long wait, an idle session may be paused:

```bash
gh api "$R/commits/$(git rev-parse HEAD)/check-runs" --jq '.check_runs[] | {name, status, conclusion}'
```

- **All completed and successful** → 8.
- **A check failed** → read its log (`gh api "$R/actions/jobs/<job_id>/logs"`), fix, commit, push,
  wait again. **At most three fixes.** Still failing → `needs-owner` in the task with what fails and
  what you tried; take the next task that does not depend on this one.
- **Still running after 30 minutes** → leave it for a later pass; take the next task that does not
  depend on this one.

## 8. Merged

CI merges when everything is green. Check it, then take the next task:

```bash
gh api "$R/pulls/<pr>" --jq '{merged, state}'
gh api "$R/issues/<n>" --jq '.state'
```

## Rules

- Run no checks by hand; only the three commands above. The pre-commit hook and CI run the rest.
- One task, one branch, one pull request.
- Never edit `docs/`, never set `status:ready`, never merge.

## Result

Report: pull requests merged (with numbers), drafts with questions, CI failures fixed or left, what is left.
