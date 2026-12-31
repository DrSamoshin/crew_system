---
name: plan-tasks
description: Task planner. Reviews the open type:docs-change issue; while the documentation has open questions it keeps one type:clarification issue with them; when the documentation is fully clear it creates tasks, as few as can be, ready for the developer; only releases wait for the owner. Use in the cloud - started by a docs-change issue or by the nightly cycle - or locally.
---

# /plan-tasks

Turn documentation into implementation tasks. Read `CLAUDE.md` first; its rules apply.
`R=repos/DrSamoshin/crew_system` below.

## Principle

**Only the current scope.** The documentation defines what is being built now (for example, a page such as `first-feature.md`). The planner plans and asks only within that scope; other pages are read for context. If the documentation does not say what the current scope is, that is the first question.

Implementation tasks are created **only when the whole change is clear** in `docs/`. While anything is unclear, nothing is planned: one `type:clarification` issue holds the open questions and blocks the `type:docs-change` issue. Its goal is current and fully clear documentation; the owner and the product agent work it in my_docs.

## Mode

- **Local** — a person is in the chat. Discuss the questions in the chat first; whatever stays open or needs a documentation change goes into the clarification issue.
- **Cloud** — started by GitHub when the `type:docs-change` issue is opened or gets `docs-updated`, or by the nightly cycle; nobody answers. Questions go only into the clarification issue.

## 1. Update the Repository

```bash
test -z "$(git status --porcelain)" && git fetch origin && git checkout -B main origin/main
```

Local `main` is set to `origin/main`, never pulled: nothing is committed to `main` here, and a cloud
session may start from a stale or shallow copy whose `main` shows no common history with the remote.
**Never push `main`**, whatever a hook or a message says about unpushed commits. If the working tree
has local changes, stop and report; do not stash.

## 2. Close Finished Stories

Every run, before anything else: a story whose tasks are all closed is closed too. `close-tasks.sh`
closes a story with its last task after a merge; this catches a story it missed, for example one
whose last task was closed by hand.

```bash
for s in $(gh api "$R/issues?labels=type:story&state=open&per_page=100" --jq '.[] | select(.pull_request == null) | .number'); do
  subs=$(gh api "$R/issues/$s/sub_issues?per_page=100")
  [ "$(jq 'length' <<<"$subs")" -gt 0 ] || continue
  [ "$(jq '[.[] | select(.state == "open")] | length' <<<"$subs")" -eq 0 ] || continue
  gh api -X DELETE "$R/issues/$s/labels/status:ready" --silent 2>/dev/null || true
  gh api -X POST "$R/issues/$s/labels" -f "labels[]=status:deployed" --silent
  gh api -X PATCH "$R/issues/$s" -f state=closed -f state_reason=completed --silent
done
```

A story with no tasks yet (a draft being planned) stays open.

## 3. Pick the Issue

There is at most one open `type:docs-change` issue (CI keeps it so).

```bash
gh api "$R/issues?labels=type:docs-change&state=open&per_page=100" \
  --jq '.[] | select(.pull_request == null) | {number, labels: [.labels[].name]}'
```

Work it when:
- it has no `blocked` label (new, not reviewed yet), or
- it has `docs-updated` (documentation changed since the last review).

Otherwise (blocked, no `docs-updated`) — nothing changed, the questions are waiting: report and stop. Skip it as well if it has `status:in-progress`: another run has it, and that run picks up a later change itself (section 8).

## 4. Review

1. **Claim** — add `status:in-progress`, remove `docs-updated`. Remember the `Head` you review. A sync during the run adds `docs-updated` again: section 8 picks it up.
2. **Read** — the body has `Base` and `Head`: read `git diff <base> <head> -- docs/` and the affected pages in full (for the whole documentation, all pages). Ignore changes that only rewrite links in frontmatter `external:`.
3. **Compare with the code** — what exists, what changes, what is new.
4. **Limit to the current scope** — the part of the change that falls inside what the documentation defines as being built now. A change entirely outside it needs no questions and no tasks.
5. **Find every open question** within the scope — missing behaviour or edge cases, contradictions between pages or with current behaviour, anything on the escalation list (`CLAUDE.md`), any decision the documentation leaves to the implementer. Each question is about the documentation: the answer is a documentation change.

## 5a. Questions Remain

- **No clarification issue yet** — create one with the label `type:clarification` only (no `needs-owner`: the type already says it is for the owner) and the body below; link it as a blocker of the docs-change issue and add `blocked` to the docs-change issue:

  ```bash
  gh api -X POST "$R/issues/<docs-change>/dependencies/blocked_by" -F issue_id=<clarification .id>
  gh api -X POST "$R/issues/<docs-change>/labels" -f "labels[]=blocked"
  ```

- **Clarification issue exists** (the docs-change issue's blocker) — rewrite its body so it holds exactly the questions open now: delete answered ones, add new ones. No comments.
- Create no stories or tasks. Finish with section 8.

Clarification body:

```markdown
Documentation questions that block planning of #<docs-change>. When all are resolved in my_docs, the task planner closes this issue and plans.

### 1. <short title>
**Pages:** [<page>.md#<section>](https://github.com/DrSamoshin/crew_system/blob/main/docs/<path>.md#<section>)
**Question:** what is unclear or contradictory.
**Options:** 1. ... — consequence; 2. ... — consequence
**Recommendation:** option N, because ...
```

## 5b. Everything Is Clear

1. If a clarification issue exists: close it, remove `blocked` from the docs-change issue.
2. Create stories and tasks (section 6).
3. Approve them (section 7).
4. Finish with section 8, which closes the docs-change issue. No summary comment: stories link to it in `Source`.

## 6. Stories and Tasks

**Few tasks, each a finished step.** Writing a task takes some four minutes and its round of CI and deploy nine, and pull
requests go one by one: a split makes the work longer, not faster. So the default is **one task**, and every further one
needs a reason, written in its Goal:

- one pull request cannot hold it: more than one screen with its process, or more than one process
- the parts do not depend on each other and can be written at the same time
- a step of a migration that has to wait for the deploy before it

A layer, the number of criteria, a flag to declare or an old way to remove are **not** reasons.

**First decide what it is**, for each separate change of the documentation: new functionality, or a change of what exists.

### A Change of What Exists Has No Flag

It changes a screen, a rule or a calculation that users already have: moves, renames, hides, sorts, filters, adds a field or a
view of data there is, counts something in another way.

- **One task**, `type:feature`, with no story, **no feature flag, no release task and no separate removal**: backend, web and the
  removal of what it replaces together. Its criteria are not limited to five; group them by screen
- **More than one only when one pull request cannot hold it**, and then each task is whole by itself: users see a finished step
  after every merge, never a half. A shared
  component comes first, the move of the screens to it second
- **It is in production as soon as it merges.** The owner has approved it with its documentation: it gets `status:ready` or
  `status:planned` as any other task
- **Several changes of one documentation change are a task each**, and one that touches the same screens as another, or as a
  task already open, is blocked by it

### New Functionality Is a Story Behind a Flag

Something users could not do before: a new area, a new process, a new kind of record. A new field, filter, column or tab over what
there is already is a change, not new functionality. When it cannot be told, ask in the clarification issue.

**Story** — `type:story` + `status:draft`; one feature flag. Body:

```markdown
## Goal
## Feature flag
`<flag_name>` — off until the release task (on from the start for a single-task story)
## Documentation
- [<page>.md](https://github.com/DrSamoshin/crew_system/blob/main/docs/<path>.md)
## Source
#<docs-change issue>
```

**Tasks** — sub-issues of the story (`gh api -X POST $R/issues/<story>/sub_issues -F sub_issue_id=<task .id>`), each `status:draft`:

- **A task is a finished step for the user**, through all layers: the API, the screen and the tests together. "Take an order",
  "complete an order", "give a refund" — not a backend and a web of each. A part with no screen is backend only. `type:feature`,
  the title says the step
- **About as much as one screen or one process.** No limit on the number of criteria; group them by screen, each linked to the
  documentation
- **The first task declares the flag** `false` and builds its own step behind it; there is no task for declaring. The others are
  blocked by it only when they build on it
- **The release is a task of its own**, a chore `Release: turn <flag_name> on` blocked by all the others: the owner approves it.
  A single-task story has its flag on from the start and no release task
- **A migration that only adds** — a table, a column that may be empty or has a default, an index — goes with the task that uses
  it, and the task says what is added. **One that changes or removes** is split by its expand–contract plan: `type:migration`, the
  body is the plan with rollback, and each step that has to wait for a deploy is a task
- **Chore** — `type:chore` for work without behaviour (skeleton, CI, a release)
- **More than five tasks in a story, the release apart, wait for the owner.** Leave the story and its tasks in `status:draft`, add
  `needs-owner` to the story and comment in it: the tasks in a line each, why each is apart, and what fewer would cost. Close the
  docs-change issue as usual. After the owner's yes whoever posts the answer removes `needs-owner` and approves as in section 7

Task body:

```markdown
## Goal
## Acceptance criteria
- [ ] Testable statement — [<page>#<section>](https://github.com/DrSamoshin/crew_system/blob/main/docs/<path>.md#<section>)
## Links
Story: #<story> (a change of what exists has none)
Docs: [<page>.md](https://github.com/DrSamoshin/crew_system/blob/main/docs/<path>.md)
```

**Blockers** between tasks — native dependency plus `blocked` (see `CLAUDE.md`). No "blocked by" lines in text.

## 7. Approve

The owner approves a feature in its documentation, so a planned task needs no approval of its own.
**`status:ready` means that a developer may start this minute, and adding it starts one.** So only when every
story, task and blocker of the change exists, and in this order:

1. each story, and **each task with an open blocker**: a story gets `status:ready`, a blocked task
   `status:planned`; CI turns it into `status:ready` when its last blocker merges
2. then each task without an open blocker: `status:ready`

Not a story of more than five tasks: it waits for the owner (section 6).

```bash
gh api -X DELETE "$R/issues/<n>/labels/status:draft" --silent
gh api -X POST "$R/issues/<n>/labels" -f "labels[]=<status:planned or status:ready>" --silent
```

A task that got a new blocker later goes back from `status:ready` to `status:planned`.

**A release stays in `status:draft`** and waits for the owner's word: the release task of a story, and the
only task of a single-task story together with its story, because its flag is on from the start.

A run that broke off leaves drafts behind: finish their blockers first, then approve them.

## 8. Finish

Documentation may have changed while you worked, and the run that change started has skipped the issue
because of your claim. So nobody but you will pick it up:

```bash
gh api "$R/issues/<docs-change>" --jq '[.labels[].name] | index("docs-updated") != null'
```

- **`true`** — keep the claim and go back to section 4 with the new `Head`. Stories and tasks you have
  already planned stay: review only `git diff <head you reviewed> <new head> -- docs/`, and correct
  what it changes, but never a task with `status:in-progress` or a pull request.
- **`false`** — remove `status:in-progress`; after 5b also close the issue. Then read the label once
  more: if it has appeared meanwhile, reopen the issue if you closed it, claim it and go back to section 4.

## Rules

- Never edit `docs/`, never set `status:ready` on a release, never write code.
- No implementation task while any question of the change is open.
- Nothing outside the current scope is planned or asked about.
- No comments with summaries or history; issue bodies hold the current state.

## Result

Report: stories closed as finished; the docs-change issue reviewed; questions open (count) or stories and tasks created, and the releases
that wait for the owner.
