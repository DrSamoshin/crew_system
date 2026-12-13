# Crew System

Agent-driven project. Process: the `agentic-development` topic of my_docs. Product documentation: `docs/`.

## Rules for All Agents

- **`docs/` is read-only.** It is a copy of the crew_system topic from my_docs, synced by CI; pull requests that change it fail. If documentation is wrong, unclear or missing, it goes into a `type:clarification` issue (see Questions).
- **Documentation first.** Behaviour comes from `docs/`; tasks are derived from it, never the other way round.
- **GitHub through REST only.** Use `gh api repos/DrSamoshin/crew_system/...`. Do not use `gh issue`, `gh pr`, `gh project` or GraphQL: they are blocked for the cloud agent. Same commands locally and in the cloud.
- **Repository:** `DrSamoshin/crew_system`. Branches: `dev` collects agents' work; `main` is production and changes only by a promotion the owner approves, a fix for a bug found in production, or the documentation sync. See Branches.
- **Escalate to the owner, never decide alone:** database schema and migrations, new dependencies, public API, money and personal data, removing functionality, agent rules and permissions, CI gates and thresholds.
- **Language:** English in issues, comments, code and commits.
- **Links to documentation** are clickable links to the file on `main`: `[rights-and-roles.md#rights](https://github.com/DrSamoshin/crew_system/blob/main/docs/operations/access/rights-and-roles.md#rights)`, never bare paths.
- **No milestones.** Order comes from priority and blockers.

## Labels

- **Task status** (one per open task): `status:idea`, `status:draft` (proposed, waits for the owner), `status:ready` (owner only), `status:in-progress`, `status:in-review`, `status:merged` (in `dev`, waiting for a promotion), `status:deployed` (in production).
- **Story status:** `status:draft`, `status:in-progress`, `status:deployed`, `status:released`.
- **Overlays:** `needs-owner` (question waits for the owner), `owner-later`, `blocked`, `deploy-blocked` (a rollback happened; see Deploy).
- **Type:** `type:story`, `type:feature`, `type:bug`, `type:chore`, `type:migration`, `type:docs-change` (documentation changed, work for the task planner), `type:clarification` (open documentation questions for the owner and the product agent).
- **Other:** `docs-updated` (documentation changed since the last review), `support`, `release-ready`, priority `p0` / `p1` / `p2`.
- Agents set `status:ready` only on a `type:bug` whose expected behaviour is clear from `docs/` (triage). Never on any other task.

## Tasks

- One task, one pull request, one layer: backend or web. A web task is blocked by its backend task.
- A migration is its own task; backend tasks that use it are blocked by it.
- At most 5 acceptance criteria per task, each traced to `docs/` with a link.
- Implementation tasks exist only when the documentation of the change is fully clear; until then a `type:clarification` issue holds the open questions.
- Only the current scope, as the documentation defines it, is planned.

## Feature Flags

Process: [principles](https://github.com/DrSamoshin/my_docs/blob/main/docs/wiki/topics/agentic-development/principles.md#feature-flags) in my_docs.

- **Every feature has a flag**, a constant in the code; the feature's logic sits behind it. Flags are not configuration and are never switched in production without a deploy.
- **A story of several tasks** starts with a chore that declares its flag `false` — it blocks every other task of the story — and ends with the **release task** that sets it `true`, blocked by all the others. The release task is the release: the owner releases by approving it.
- **A single-task story** declares its flag `true` in that task.
- **Flags are never deleted.** A released feature with a bug is fixed, never switched off. Retiring a feature (flag `false`, code removed by a separate task) is the owner's decision.
- **Rewriting existing behaviour is a new feature** with its own flag; the old code is removed by a separate task.
- Tests turn flags on themselves.

## Bugs and Deploy

- **Bugs are fixed without the owner's approval** when the expected behaviour is clear from `docs/`; otherwise ask with `needs-owner`. A fix touching the escalation list still waits for the owner before it merges.
- **A fix goes into the branch where the bug was found.** Found in production (production errors, complaints from users): branch from `main`, pull request to `main`; it deploys at once. Found in work not yet promoted (recent changes, a preview): branch from `dev`, pull request to `dev`. Found in both: `main`; the merge back carries it to `dev`. Triage records which.
- **One deploy at a time.** A deploy to production waits until the previous one is confirmed healthy.
- **Deploy freeze.** After a rollback CI opens a `p0` `type:bug` with `deploy-blocked`. While it is open nothing merges into `main` except the pull request that closes it; work keeps merging into `dev`. The fix goes forward; never revert the faulty commit. The developer takes it first.

## Branches

- **A task**: branch `task/<n>-<name>` from `dev`, pull request to `dev`; merges automatically when the gates pass. The task moves to `status:merged`.
- **A promotion**: one pull request from `dev` to `main`, opened or updated by the reporter after each cycle with the tasks it carries. The label `preview` brings up an ephemeral environment from `dev`. Only the owner approves it; after it merges, its tasks move to `status:deployed`.
- **A fix**: see Bugs and Deploy.
- **`main` is merged back into `dev`** automatically after every promotion, fix and documentation sync. Never merge `dev` into `main` any other way.

## Blockers

A dependency is a native GitHub dependency plus the `blocked` label:

```bash
gh api -X POST repos/DrSamoshin/crew_system/issues/<blocked>/dependencies/blocked_by -F issue_id=<blocker .id>
gh api -X POST repos/DrSamoshin/crew_system/issues/<blocked>/labels -f "labels[]=blocked"
```

Whoever closes an issue checks the issues it blocks (`.../issues/<n>/dependencies/blocking`) and removes `blocked` from those with no open blockers left.

## Claiming

An agent claims an issue by adding `status:in-progress` before any work. An issue that already has `status:in-progress` belongs to another run: skip it.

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

In a local chat session, discuss with the owner in the chat first; anything that changes documented behaviour still goes to the documentation through a clarification issue.

## Skills

- `/plan-tasks` — task planner: reviews the `type:docs-change` issue, keeps the clarification issue current, plans when everything is clear.
