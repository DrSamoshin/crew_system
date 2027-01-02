# Crew System

Agent-driven project. Process: the `agentic-development` topic of my_docs. Product documentation: `docs/`.

## Rules for All Agents

- **`docs/` is read-only.** It is a copy of the crew_system topic from my_docs, synced by CI and replaced as a whole on every sync. `.claude/settings.json` denies editing it, and the pre-commit hook refuses a commit that changes it. If documentation is wrong, unclear or missing, it goes into a `type:clarification` issue (see Questions).
- **Documentation first.** Behaviour comes from `docs/`; tasks are derived from it, never the other way round.
- **The UI comes from the mock-ups.** How a screen looks is in `docs/web/design.md` (tokens, components, patterns, how to read the mock-ups) and the PNG in `docs/web/design/`, linked from each screen's page under Mock-ups. Build from the tokens and components, not by measuring pixels; data on the mock-ups is invented. What the mock-ups and `design.md` do not settle goes into a `type:clarification` issue, never guessed.
- **GitHub through REST only.** Use `gh api repos/DrSamoshin/crew_system/...`. Do not use `gh issue`, `gh pr`, `gh project` or GraphQL: they are blocked for the cloud agent. Same commands locally and in the cloud.
- **Repository:** `DrSamoshin/crew_system`, default branch `main`.
- **Escalate to the owner, never decide alone:** database schema and migrations, new dependencies, public API, money and personal data, removing functionality, agent rules and permissions, CI gates and thresholds. **A `status:ready` task is approved in everything it describes**, as the owner approved its documentation; anything beyond it is a question with `needs-owner`. No later stage waits for another approval.
- **Language:** English in issues, comments, code and commits.
- **Links to documentation** are clickable links to the file on `main`: `[rights-and-roles.md#rights](https://github.com/DrSamoshin/crew_system/blob/main/docs/operations/access/rights-and-roles.md#rights)`, never bare paths.
- **No milestones.** Order comes from priority and blockers.
- **Agents run no checks by hand.** In a session only `make generate`, `go mod tidy` and `npm install --ignore-scripts` are allowed: generation gives the interfaces and types to write against, the other two update lockfiles. The pre-commit hook checks the types of the web and runs the tests that need no database; build, linters and tests with a database run only in CI. Generated code (`sqlc`, `oapi-codegen`, web types) is never committed; lockfiles (`backend/go.sum`, `web/package-lock.json`) are, updated in the same commit as the dependency.

## Labels

- **Task status** (one per open task): `status:idea`, `status:draft` (proposed, waits for the owner), `status:planned` (approved, waits for its blockers), `status:ready` (approved and free; adding it starts a developer), `status:in-progress`, `status:in-review`, `status:deployed`.
- **Story status:** `status:draft`, `status:in-progress`, `status:deployed`, `status:released`.
- **Overlays:** `ci-failed` (CI could not merge its pull request; adding it starts a repair), `pr-queue` (written and pushed, waits for its pull request), `pr-turn` (its pull request is to be opened; adding it starts a developer), `needs-owner` (question waits for the owner), `owner-later`, `blocked`, `deploy-blocked` (a rollback happened; see Deploy).
- **A task is a finished step for the user**, through all layers; a story has as few as can be, and more than five wait for the owner. See `/plan-tasks`.
- **Type:** `type:story`, `type:feature`, `type:bug`, `type:chore`, `type:migration`, `type:docs-change` (documentation changed, work for the task planner), `type:clarification` (open documentation questions for the owner and the product agent).
- **Other:** `docs-updated` (documentation changed since the last review), `support`, `release-ready`, priority `p0` / `p1` / `p2`.
- `status:ready` is set by the task planner on every task it plans that has no open blocker, except a release; by CI on a `status:planned` task when its last blocker merges, and on a failed deploy; by the nightly cycle; by the owner's word; and by triage on a `type:bug` whose expected behaviour is clear from `docs/`. Never otherwise. The owner approves a feature in its documentation; the planner plans only what is fully clear there.
- **A change of what exists waits for nobody**: the owner approved it with its documentation.
- **A release waits for the owner**: the release task of a story, and the only task of a single-task story, whose flag is on from the start, stay in `status:draft` until the owner's word.

## Feature Flags

Process: [principles](https://github.com/DrSamoshin/my_docs/blob/main/docs/wiki/topics/agentic-development/principles.md#feature-flags) in my_docs.

- **Only new functionality has a flag**: something users could not do before. **A change of what exists has none**, whatever its size: the new way replaces the old in the same task, and it is in production as soon as it merges. Its task says that there is no flag. Which is which is in `/plan-tasks`.
- **The flag is** a constant in the code; the feature's logic sits behind it. Flags are not configuration and are never switched in production without a deploy.
- **A story of several tasks** declares its flag `false` in its first task, together with that task's own work, and ends with the **release task** that sets it `true`, blocked by all the others. The release task is the release: the owner releases by approving it.
- **A single-task story** declares its flag `true` in that task.
- **Flags are never deleted.** A released feature with a bug is fixed, never switched off. Retiring a feature (flag `false`, code removed by a separate task) is the owner's decision.
- Tests turn flags on themselves.

## Bugs and Deploy

- **A task closes at the merge** and frees what waited for it; `status:deployed` comes after a healthy deploy.
- **Bugs are fixed without the owner's approval** when the expected behaviour is clear from `docs/`; otherwise ask with `needs-owner`. A fix touching the escalation list still waits for the owner before it merges.
- **One merge, one deploy.** The next pull request merges only after the previous deploy is confirmed healthy.
- **Deploy freeze.** After a rollback CI opens a `p0` `type:bug` with `deploy-blocked`. While it is open nothing merges except the pull request that closes it. The fix goes forward; never revert the faulty commit. It starts a developer at once, and its pull request waits for nobody.

## Blockers

A dependency is a native GitHub dependency plus the `blocked` label:

```bash
gh api -X POST repos/DrSamoshin/crew_system/issues/<blocked>/dependencies/blocked_by -F issue_id=<blocker .id>
gh api -X POST repos/DrSamoshin/crew_system/issues/<blocked>/labels -f "labels[]=blocked"
```

Whoever closes an issue checks the issues it blocks (`.../issues/<n>/dependencies/blocking`), removes `blocked` from those with no open blockers left, and turns their `status:planned` into `status:ready`. CI does it for every merge. A task with an open blocker is never `status:ready`.

## Claiming

An agent claims an issue by adding `status:in-progress` before any work. An issue that already has `status:in-progress` belongs to another run: skip it. The developer first removes the label that started it.

## Comments

Every agent comment starts with its role in bold, for example `**Task planner**`. Locally comments are posted from the owner's account, so the role line is the only way to tell them apart.

## Questions

- **About the documentation** (unclear, missing, contradictory) — not a comment: the question goes into the open `type:clarification` issue, whose body is the current list of open questions. Answered questions are deleted from it; no history is kept. It carries only `type:clarification`, no `needs-owner`.
- **Other questions to the owner** (for example, in a pull request) — a comment plus the `needs-owner` label:

```markdown
**<Role>** — question

**Context:** what is being decided and why it matters, with links.
**Options:**
1. ... — consequence
2. ... — consequence
**Recommendation:** option N, because ...
```

**Whoever answers a question on a task** posts the answer (`**Owner** — answer`, or the role that speaks for the owner), removes `needs-owner` and `status:in-review`, and adds `status:ready` last: that starts a developer.

In a local chat session, discuss with the owner in the chat first; anything that changes documented behaviour still goes to the documentation through a clarification issue.

## Review

- Before committing, the developer calls the `reviewer` subagent (`.claude/agents/reviewer.md`), passing it the task, its story, the migration plan if any, and the diff. The reviewer has only `Read`, `Grep` and `Glob`. It returns a list of inaccuracies against `docs/` and these rules. **It informs and never blocks**; the developer decides what is committed.
- A question the notes raise, or something on the escalation list the approved task does not describe, goes to the owner as a draft pull request with `needs-owner`.
- Every gate before `main` is CI. A cloud session cannot create check runs or commit statuses.

## Checks

- **Pre-commit** (`.githooks/pre-commit`, switched on by the `SessionStart` hook in `.claude/settings.json`): refuses a commit that changes `docs/`, checks the types of the web (`tsc`), runs the tests that need no database for the staged part (`go test -short ./...` in `backend/`, `vitest related` in `web/`), refuses a staged `go.mod`/`go.sum` or `package.json`/`package-lock.json` that is out of sync (run `go mod tidy` or `npm install --ignore-scripts`), and formats staged files. Never bypass it with `--no-verify`.
- **Pull request** (CI): code generation, build, linters, unit and integration tests with a database, migrations and seeds, dependency audit, secret scanning.
- A check is not repeated across pull request, merge and deploy. Pre-commit is the exception: it can be skipped and guarantees nothing, so it may repeat a pull request check to fail earlier. No end-to-end tests for now.

## Developer and CI

- **One run, one task.** GitHub starts a developer when a task gets `status:ready`, `pr-turn` or `ci-failed`. It writes the code, pushes the branch and puts the task in the queue; when no pull request is open, it opens the first one of the queue, with the current `main` merged in. Then it ends: it waits neither for its turn nor for CI.
- **After every merge CI wakes a developer** with `pr-turn` for the next pull request of the queue. Every half an hour it also starts again what an event did not start.
- **One open pull request at a time**; tasks that do not depend on each other are written in parallel and open their pull requests in the order they were finished, `p0` first.
- **CI merges a green pull request.** When a check fails or it conflicts with `main`, CI labels the task `ci-failed`, and a new run repairs it; after three repairs CI adds `needs-owner`.

## Skills

- `/cycle` — the nightly safety net: runs `/plan-tasks`, releases claims older than 3 hours, starts again what no event started. It writes no code. The nightly cloud task runs only this.
- `/plan-tasks` — task planner: reviews the `type:docs-change` issue, keeps the clarification issue current, plans when everything is clear. A cloud task of its own runs it as soon as that issue is opened or gets `docs-updated`; the nightly cycle is the fallback. Only the planner closes a `type:docs-change` issue. The rules for stories and tasks live in this skill.
- `/review` — the owner's session: approves releases and other drafts (`status:ready`) and answers `needs-owner` questions. Local only; only the owner starts it (`disable-model-invocation`).
- `/architect` — the owner's check of the whole system: queries, tables, architecture. Writes its findings as `status:draft` tasks and changes nothing. Local only; only the owner starts it (`disable-model-invocation`).
- `/develop` — developer: one run, one task; takes the reviewer's notes, puts the task in the queue and ends; opens the next pull request of the queue; repairs one that CI could not merge.

## Subagents

- `reviewer` — notes on one task's change against `docs/` and the rules; read-only, informs only.
