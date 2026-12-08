# Crew System

Agent-driven project. Process: the `agentic-development` topic of my_docs. Product documentation: `docs/`.

## Rules for All Agents

- **`docs/` is read-only.** It is a copy of the crew_system topic from my_docs, synced by CI; pull requests that change it fail. If documentation is wrong, unclear or missing, it goes into a `type:clarification` issue (see Questions).
- **Documentation first.** Behaviour comes from `docs/`; tasks are derived from it, never the other way round.
- **GitHub through REST only.** Use `gh api repos/DrSamoshin/crew_system/...`. Do not use `gh issue`, `gh pr`, `gh project` or GraphQL: they are blocked for the cloud agent. Same commands locally and in the cloud.
- **Repository:** `DrSamoshin/crew_system`, default branch `main`.
- **Escalate to the owner, never decide alone:** database schema and migrations, new dependencies, public API, money and personal data, removing functionality, agent rules and permissions, CI gates and thresholds.
- **Language:** English in issues, comments, code and commits.
- **Links to documentation** are clickable links to the file on `main`: `[rights-and-roles.md#rights](https://github.com/DrSamoshin/crew_system/blob/main/docs/operations/access/rights-and-roles.md#rights)`, never bare paths.
- **No milestones.** Order comes from priority and blockers.

## Labels

- **Task status** (one per open task): `status:idea`, `status:draft` (proposed, waits for the owner), `status:ready` (owner only), `status:in-progress`, `status:in-review`, `status:deployed`.
- **Story status:** `status:draft`, `status:in-progress`, `status:deployed`, `status:released`.
- **Overlays:** `needs-owner` (question waits for the owner), `owner-later`, `blocked`.
- **Type:** `type:story`, `type:feature`, `type:bug`, `type:chore`, `type:migration`, `type:docs-change` (documentation changed, work for the task planner), `type:clarification` (open documentation questions for the owner and the product agent).
- **Other:** `docs-updated` (documentation changed since the last review), `support`, `release-ready`, priority `p0` / `p1` / `p2`.
- Agents never set `status:ready`.

## Tasks

- One task, one pull request, one layer: backend or web. A web task is blocked by its backend task.
- A migration is its own task; backend tasks that use it are blocked by it.
- At most 5 acceptance criteria per task, each traced to `docs/` with a link.
- Implementation tasks exist only when the documentation of the change is fully clear; until then a `type:clarification` issue holds the open questions.
- Only the current scope, as the documentation defines it, is planned.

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
