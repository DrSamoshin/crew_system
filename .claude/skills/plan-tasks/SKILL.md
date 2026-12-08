---
name: plan-tasks
description: Task planner. Turns open type:docs-change issues into stories with small draft tasks, and into docs-request issues where the documentation is not clear enough. Use in the nightly cloud run or locally with an optional issue number.
---

# /plan-tasks [issue]

Turn documentation changes into stories and tasks. Read `CLAUDE.md` first; its rules apply.
`R=repos/DrSamoshin/crew_system` below.

## Principle

A development task is created **only when everything it needs is clear in `docs/`**. Where the documentation is unclear, contradictory or missing, the planner creates no development task for that part: it opens a `type:docs-request` for the owner and the product agent instead, and plans that part after the documentation change arrives.

## Mode

- **Local** — a person is in the chat. Ask questions in the chat and wait for the answer.
- **Cloud** — scheduled run, nobody answers. Ask questions as comments with `needs-owner` and move on.

## 1. Update the Repository

```bash
git fetch origin && git switch main && git pull --ff-only origin main
```

If the working tree has local changes or the pull fails, stop and report; do not stash or reset.

## 2. Pick Issues

- With an argument: that issue only (it must be open and have `type:docs-change`).
- Without: open `type:docs-change` issues, oldest first, that have no `status:in-progress` — plus those with `status:in-progress` and `needs-owner` where the owner has answered since the last task planner comment.

```bash
gh api "$R/issues?labels=type:docs-change&state=open&sort=created&direction=asc&per_page=100" \
  --jq '.[] | select(.pull_request == null) | {number, title, labels: [.labels[].name]}'
```

Also read all open `type:docs-request` issues: a docs change may resolve them (step 3.3).

Nothing to do: report that and stop.

## 3. For Each docs-change Issue

1. **Claim** — add `status:in-progress`. From now on new syncs open a new issue.
2. **Read the change.**
   - Auto-opened issue: the body has `Base` and `Head`; read `git diff <base> <head> -- docs/` and the changed pages in full.
   - Opened by the owner: the body names pages or sections; read them in full.
   - Read comments: earlier questions and answers.
   - Ignore changes that only rewrite links in frontmatter `external:`.
3. **Resolve docs-requests.** For each open `type:docs-request` whose requested change is now in `docs/`: comment `**Task planner** — resolved by #<docs-change>`, close it, and add its "Plan after" scope to the work of this run. If the change is only partly there, comment what is still missing and leave it open.
4. **Compare with the code** — what exists, what changes, what is new. Check open issues that cover the same pages: update them instead of creating duplicates; tasks already `status:in-progress` are not changed silently, ask.
5. **Check the documentation** for each part of the change: missing behaviour or edge cases, contradictions between pages or with current behaviour, anything on the escalation list (`CLAUDE.md`).
   - **Needs a documentation change** → a `type:docs-request` (section 5). No development task for that part in this run.
   - **Needs only an owner decision that does not change documented behaviour** (for example, approving a dependency) → a question (Questions in `CLAUDE.md`); in the cloud, plan nothing for that part until it is answered.
   - In a local session, discuss with the owner first; whatever changes behaviour still becomes a `docs-request`, because `docs/` is the source of truth, not the chat.
6. **Plan what is clear** — stories and tasks (section 4).
7. **Close** — a comment `**Task planner** — planned` listing stories, tasks and docs-requests created or updated (or the reason nothing was needed), remove `status:in-progress`, close the issue. If a question without a docs-request is still open, keep the issue claimed with `needs-owner` instead of closing it.

## 4. Stories and Tasks

**Story** — `type:story` + `status:draft`; one feature flag. Body:

```markdown
## Goal
## Feature flag
`<flag_name>` — off until the owner runs /release
## Documentation
- [<page>.md](https://github.com/DrSamoshin/crew_system/blob/main/docs/<path>.md)
## Source
#<docs-change issue>
```

**Tasks** — sub-issues of the story (`gh api -X POST $R/issues/<story>/sub_issues -F sub_issue_id=<task .id>`), each `status:draft`:

- **One layer per task.** Backend (`type:feature`, title starts with `Backend:`) — service, API, tests. Web (`type:feature`, title starts with `Web:`) — screen, client, e2e; blocked by its backend task. A task with no user interface (rights check, audit log) is backend only.
- **Migration is its own task** — `type:migration`, body is the expand–contract plan with rollback; the backend tasks that use the tables are blocked by it.
- **Chore** — `type:chore` for work without behaviour (skeleton, CI, flags).
- **At most 5 acceptance criteria.** More → split the task.
- **Every criterion traces to the documentation** with a link to the page and section. Nothing invented: behaviour missing from `docs/` is a `docs-request`, not a criterion.

Task body:

```markdown
## Goal
## Acceptance criteria
- [ ] Testable statement — [<page>#<section>](https://github.com/DrSamoshin/crew_system/blob/main/docs/<path>.md#<section>)
## Links
Story: #<story>
Docs: [<page>.md](https://github.com/DrSamoshin/crew_system/blob/main/docs/<path>.md)
```

**Blockers** — every dependency between issues is a native GitHub dependency plus the `blocked` label; no "Blocked by" lines in text:

```bash
gh api -X POST "$R/issues/<blocked>/dependencies/blocked_by" -F issue_id=<blocker .id, not number>
gh api -X POST "$R/issues/<blocked>/labels" -f "labels[]=blocked"
```

Only an issue can block an issue. No milestones.

## 5. docs-request

`type:docs-request` — a documentation change for the owner and the product agent in my_docs. Body:

```markdown
## What to change
Pages and sections in my_docs (crew_system topic) and the change needed.
## Why
The gap or conflict found, with links to the synced pages.
## Proposed resolution
What the planner recommends; options if there is a real choice.
## Plan after
What the planner will plan when this change arrives (pages, story or flag).
## Source
#<docs-change issue>
```

Existing tasks that cannot proceed without it (rare: normally there are none, because unclear parts are not planned) get it as a native blocker.

## Rules

- Never edit `docs/`, never set `status:ready`, never write code.
- No development task while its part of the documentation has an open question.
- A large change may produce several stories, one per feature flag.

## Result

Report per issue: stories, tasks and docs-requests created, updated or closed; questions asked; issues closed or left waiting.
