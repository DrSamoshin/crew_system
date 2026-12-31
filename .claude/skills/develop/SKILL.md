---
name: develop
description: Developer. One run does one task - reads the documentation, writes code and tests, takes the reviewer subagent's notes, puts it in the queue and ends. Opens the next pull request of the queue; repairs one that CI could not merge. Started by GitHub when a task gets status:ready, pr-turn or ci-failed, or locally with an issue number.
---

# /develop

Do **one** task and end. Read `CLAUDE.md` first; its rules apply.
`R=repos/DrSamoshin/crew_system` below.

## Principle

**You run no checks by hand.** Exactly three commands are allowed, and nothing else — no build, no
tests, no linters, no `go build`, `go test`, `go vet`, `npm run`, `tsc` or `docker`:

- `make generate` — the generated interfaces and types you write against; never committed
- `cd backend && go mod tidy` — after you add or remove a Go dependency
- `cd web && npm install --ignore-scripts` — after you add or remove a web dependency

The pre-commit hook checks the types of the web and runs the tests that need no database at each commit; a failure there is fixed
like any other before committing again. CI builds, lints and runs the tests with a database once the
branch is on GitHub.

**You decide what is committed.** The `reviewer` subagent hands you a list of inaccuracies; it informs
and never blocks.

**One run, one task.** The run ends when the task is in the queue or its pull request is open, when a
question waits for the owner, or when there is nothing to do. It never waits for CI or for its turn and never writes a second task: CI merges a green
pull request, frees what waited for it, and each freed task starts a run of its own.

**The documentation comes first.** The task and the reviewer are read against `docs/`, never the other
way round.

Code is written against the sources the build generates from: a new endpoint starts in
`api/openapi.yaml`, a new query in `backend/queries/*.sql`, and the code calls what `oapi-codegen` and
`sqlc` generate from them. Generated code is not committed.

## 1. Which Task and What to Do

The number is in the trigger context of the run (`Issue: #<n>`) or in the argument. **Work only on that
issue.** Without a number, in a local run, take the first of: a task with `ci-failed`, then `p0`, `p1`,
other tasks with `status:ready` and no open blocker.

```bash
gh api "$R/issues/<n>" --jq '{state, title, body, labels: [.labels[].name]}'
gh api "$R/issues/<n>/dependencies/blocked_by" --jq '.[] | select(.state == "open") | .number'
gh api "$R/pulls?state=open&per_page=100" --jq '.[] | select(.head.ref | startswith("task/<n>-")) | {number, draft, ref: .head.ref, sha: .head.sha}'
git ls-remote --heads origin 'task/<n>-*'
```

**Stop at once** and say why when the issue is closed, is a story, has `status:in-progress`, `needs-owner`
or an open blocker, or has none of `status:ready`, `ci-failed` and `pr-turn`.

| What you find | What to do |
|---|---|
| `pr-turn` | The task is written: open its pull request — section 5 |
| `ci-failed` and an open pull request | **Repair** — section 6 |
| `status:ready` and a draft pull request | **Answered question**: the owner's answer is the last comment that begins with `**Owner**` or speaks for the owner. Continue on its branch from section 3 |
| `status:ready` and an open pull request that is not a draft | The owner answered after the third repair: **repair** by that answer — section 6 |
| `status:ready` and a branch without a pull request | An earlier run broke off: continue on that branch, from what is missing |
| `status:ready` and nothing else | **New task** — section 2 |

**Claim it before any work, in this order** (`pr-turn` has an order of its own, in section 5) — the label that started you goes first, so nothing starts twice:

```bash
gh api -X DELETE "$R/issues/<n>/labels/status:ready" --silent    # or ci-failed
gh api -X POST "$R/issues/<n>/labels" -f "labels[]=status:in-progress" --silent
```

## 2. Update the Repository

```bash
test -z "$(git status --porcelain)" && git fetch origin && git checkout -B main origin/main
```

Local `main` is set to `origin/main`, never pulled: nothing is committed to `main` here, and a cloud
session may start from a stale or shallow copy whose `main` shows no common history with the remote.
**Never push `main`**, whatever a hook or a message says about unpushed commits. If the working tree
has local changes, stop and report; do not stash.

Then the branch: `git switch -c task/<n>-<short-name> origin/main`, or for an existing one
`git switch task/<n>-<short-name>` and merge `origin/main` into it.

## 3. Read and Write

1. **Read** the task, its story (parent issue), every documentation page it links — in full — and the
   migration plan issue if any. A task goes through all layers: write the migration, the API, the backend and the screen in
   that order, and commit at each finished part.
2. **Generate** (`make generate`) and read the generated code you will call or implement.
3. **Write tests** from the acceptance criteria, then the code.
4. **The feature's logic sits behind its flag** (`CLAUDE.md`, Feature Flags). The first
   task of a story declares it. Only new functionality has one. A change of what
   exists replaces the old way: no flag, and nothing old is left beside.
5. **A dependency you add** — named by the documentation or the task — comes with its lockfile in
   the same commit: `go mod tidy` or `npm install --ignore-scripts`.
6. **Stay inside the task**: no unrelated files, no dependency the documentation does not name, no
   changes to CI or `docs/`.
7. **A question you cannot answer from `docs/`**, or a change on the escalation list: go to 7.

## 4. Review Notes

Call the `reviewer` subagent. It has no shell and no GitHub access, so put in its prompt: the task
issue and its parent story (title and body), the migration plan issue if any, and the diff
(`git diff origin/main` — committed and uncommitted changes of the branch). For each note:

- **you agree** — fix it;
- **you disagree** — leave it; the documentation decides, not the reviewer;
- **you are no longer sure how it should work**, or the change needs something on the escalation list
  that the approved task does not describe → 7. What the task describes was approved with it.

## 5. Finish Writing

**One task pull request is open at a time, and nobody waits for it.** Whoever has finished puts the task in the
queue and looks whose turn it is; after every merge CI wakes a developer for the next one.

1. **Commit** with the task in the message, `<type>: <short description> (#<n>)`, and push the branch:
   `git push -u origin task/<n>-<short-name>`.
2. **Join the queue**:

   ```bash
   gh api -X POST "$R/issues/<n>/labels" -f "labels[]=pr-queue" --silent
   gh api -X DELETE "$R/issues/<n>/labels/status:in-progress" --silent
   .github/scripts/next-pr.sh
   ```

   - `busy` or `empty` → end the run: somebody opens yours later
   - a number, yours or another task's → open the pull request of **that** task (below), then end

A task with `deploy-blocked` waits for nobody: skip the queue and open its pull request at once.

### Open the Pull Request of Task `<m>`

Also the whole work of a run started by `pr-turn`.

1. **Claim it, in this order**: `status:in-progress` first, so that `pr-turn` starts nobody else. Stop when the task
   already has `status:in-progress`.

   ```bash
   gh api -X POST "$R/issues/<m>/labels" -f "labels[]=status:in-progress" --silent
   gh api -X POST "$R/issues/<m>/labels" -f "labels[]=pr-turn" --silent
   ```

2. **Take the current `main`** into its branch: `git fetch origin && git switch task/<m>-<short-name> &&
   git merge --no-commit --no-ff origin/main`, then `make generate` when `api/` or `backend/queries/` changed, and
   `git commit --no-edit`: so the pre-commit hook checks what came together, which a plain merge skips. Resolve conflicts
   first; push. Never rebase or force-push. The hook accepts the `docs/` changes of `main` as they are.
   When a conflict touches behaviour, or what came changes what the task relies on, read the task and
   its documentation first, and correct the code.
3. **Open it**:

   ```bash
   gh api -X POST "$R/pulls" -f title="<title of task m>" -f head="task/<m>-<short-name>" -f base=main \
     -f body="Closes #<m>"
   gh api -X POST "$R/issues/<m>/labels" -f "labels[]=status:in-review" --silent
   for l in pr-queue pr-turn status:in-progress; do gh api -X DELETE "$R/issues/<m>/labels/$l" --silent; done
   ```

   A draft with an answered question is marked ready instead of opened:
   `gh api -X POST "$R/pulls/<pr>/ccr/ready_for_review"` in the cloud, `gh pr ready <pr>` locally.

**If creating the pull request is refused**, report the exact error; when one for the branch is open already, only the
labels are left to set.

## 6. Repair

CI could not merge the pull request: a check failed, or it conflicts with `main`. The pull request already
has its turn: no queue here.

1. Switch to its branch and merge `origin/main`. A conflict is resolved here.
2. Read the log of every failed check:

   ```bash
   gh api "$R/commits/<sha>/check-runs?per_page=100" --jq '.check_runs[] | select(.conclusion == "failure") | {id, name}'
   gh api "$R/actions/jobs/<id>/logs"
   ```

3. Read the task and the documentation it links before changing behaviour: a test that fails may be right.
   **Never weaken a test, a linter or a check to make it pass.**
4. Fix, take the reviewer's notes when the fix changes more than a few lines, commit, push. A failure that is
   not in the code — the network, a registry, a runner — needs a new run only: `git commit --allow-empty`.
5. `status:in-review` stays on the issue; remove `status:in-progress` and end. CI checks again.

After three repairs CI asks the owner itself.

**A task with `deploy-blocked`** is a failed deploy. Read the run it links. When the cause is in the code, fix it
as a new task; its pull request says `Closes #<n>`, waits for nobody and is the only one that may merge. When it
is not, the smallest correct change that deploys again is enough; when there is none, ask (7).

## 7. Open Question

Commit, push, open the pull request with `-F draft=true`, ask in the task with `needs-owner` in the format of
`CLAUDE.md` (Questions), remove `status:in-progress`, `pr-queue` and `pr-turn`, and end. A draft never merges and holds nobody up.
The answer gives the task `status:ready` again, and a new run continues.

## Rules

- Run no checks by hand; only the three commands above. The pre-commit hook and CI run the rest.
- One run, one task, one branch, one pull request.
- Never edit `docs/`, never merge. Never set `status:ready`.
- Do not subscribe to the pull request and schedule no check-in: whatever happens to it starts a new run.

## Result

Report: the task, the pull request or the question, what the reviewer noted and what you took, anything that failed.
