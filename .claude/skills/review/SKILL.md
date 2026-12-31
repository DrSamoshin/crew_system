---
name: review
description: The owner's session. Presents releases and other drafts and sets status:ready on the owner's explicit yes; then goes through open needs-owner questions and posts the owner's answers. Run locally by the owner, never in the nightly cycle.
disable-model-invocation: true
---

# /review

Everything that waits for the owner, in one chat. Read `CLAUDE.md` first; its rules apply.
`R=repos/DrSamoshin/crew_system` below. **The owner is in the chat: nothing is decided or posted
without their explicit word.** You implement nothing.

## 1. Draft Tasks

Mostly releases: the planner approves the other tasks itself. Show a release only when its blockers are
closed; approving it turns the feature on for users.

```bash
gh api "$R/issues?labels=status:draft&state=open&per_page=100" \
  --jq '.[] | select(.pull_request == null) | {number, title, labels: [.labels[].name]}'
```

Group them by story (`type:story`; tasks are its sub-issues: `gh api "$R/issues/<story>/sub_issues"`).

For each story show: its goal and flag. For each task: goal, acceptance criteria with their links,
blockers (`gh api "$R/issues/<n>/dependencies/blocked_by"`), and **what it touches on the escalation
list** (`CLAUDE.md`) — an API change, a schema change with its migration plan, money, a new
dependency. Say it plainly: approving the task approves these.

A story with `needs-owner` has more than five tasks: show the planner's comment and ask whether to join some. On yes remove
`needs-owner` and approve the whole story, its release apart.

Then discuss with the owner, one story at a time:

- **Yes** (for a task or for the whole story) → remove `status:draft`, then set `status:ready`, which starts a
  developer at once; with an open blocker set `status:planned` instead, and CI makes it ready:

  ```bash
  gh api -X DELETE "$R/issues/<n>/labels/status:draft"
  gh api -X POST "$R/issues/<n>/labels" -f "labels[]=<status:ready or status:planned>"
  ```

- **Change** → edit the task as the owner says (`gh api -X PATCH "$R/issues/<n>" -f body=...`), show the
  new text, ask again
- **No** → leave it in `status:draft`; post the owner's reason as a comment if they want one

Nothing that is approved waits for another approval later.

## 2. Open Questions

```bash
gh api "$R/issues?labels=needs-owner&state=open&per_page=100" --jq '.[] | {number, title, pull_request: (.pull_request != null)}'
```

For each: read the thread and the related code or pages, show a short card in the question format of
`CLAUDE.md`, sorted — release blockers first, then questions blocking other tasks, then the rest.

One question at a time. The owner answers, asks, or says "skip" / "later".

- **Answer** → draft the comment (decision, reason in one line, constraints), show the exact text, post
  it after the owner confirms (`**Owner** — answer` as its first line), remove `needs-owner` and
  `status:in-review`, then add `status:ready`: a developer continues at once
- **Skip** → keep `needs-owner`
- **Later** → add `owner-later`

An answer that changes documentation: note it for a session in my_docs; documentation is never edited
here. An answer that changes a rule: say so, so it is written down, not left in a comment.

## Summary

Tasks approved, questions answered, skipped, postponed; tasks unblocked. Approved and answered tasks have
started already.
