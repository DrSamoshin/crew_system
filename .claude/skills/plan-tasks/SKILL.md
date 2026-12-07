---
name: plan-tasks
description: Task planner. Turns open type:docs-change issues into a story with tasks in status:draft, asking the owner when unclear. Use in the nightly cloud run or locally with an optional issue number.
---

# /plan-tasks [issue]

Turn documentation changes into stories and tasks. Read `CLAUDE.md` first; its rules apply.
`R=repos/DrSamoshin/crew_system` below.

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

Nothing to do: report that and stop.

## 3. For Each Issue

1. **Claim** — add `status:in-progress` (`gh api -X POST $R/issues/N/labels -f "labels[]=status:in-progress"`). From now on new syncs open a new issue.
2. **Read the change.**
   - Auto-opened issue: the body has `Base` and `Head`; read `git diff <base> <head> -- docs/` and the changed pages in full.
   - Opened by the owner: the body names pages or sections; read them in full.
   - Read comments: earlier questions and answers.
   - Ignore changes that only rewrite links in frontmatter `external:`.
3. **Compare with the code** — what exists, what changes, what is new. Check existing open issues (`type:story`, `status:draft` / `status:ready`) that cover the same pages: update them instead of creating duplicates; tasks already `status:in-progress` are not changed silently, ask.
4. **Check the change** for gaps and conflicts: missing edge cases, contradictions between pages or with current behaviour, anything on the escalation list (`CLAUDE.md`).
5. **Ask** when something blocks planning (see Questions in `CLAUDE.md`). Cloud: post the question, add `needs-owner`, leave the issue claimed, go to the next issue. Local: ask in chat, record the answer as a comment, continue.
   If documentation has to change, say so: the owner changes it in my_docs, a new sync follows.
6. **Create the story** — issue `type:story` + `status:draft`, body:

   ```markdown
   ## Goal
   ## Feature flag
   `<flag_name>` — off until the owner runs /release
   ## Documentation
   - docs/<page>.md
   ## Source
   #<docs-change issue>
   ## Proposed milestone
   ```

7. **Create tasks** — one issue per pull request, the smallest complete piece of functionality that creates or changes behaviour; `type:feature` (or `type:chore`) + `status:draft`. Use the issue template:

   ```markdown
   ## Goal
   ## Acceptance criteria
   - [ ] Testable statement, traced to docs/<page>.md
   ## Links
   Story: #<story>
   Docs: docs/<page>.md
   Migration: #<migration> (if any)
   ```

   Attach each task to the story as a sub-issue (`gh api -X POST $R/issues/<story>/sub_issues -F sub_issue_id=<task .id, not number>`). Order: dependent tasks get `blocked` and a line `Blocked by #N`.
8. **Migrations** — a database change gets a `type:migration` + `status:draft` issue with the expand–contract plan; tasks link to it.
9. **Close** — a comment `**Task planner** — planned` with the list of stories and tasks created or updated (or the reason no tasks are needed), remove `status:in-progress`, close the issue.

## Rules

- Never edit `docs/`, never set `status:ready`, never write code.
- Acceptance criteria come from the documentation; nothing invented. Missing behaviour is a question.
- A large change may produce several stories, one per feature flag.

## Result

Report per issue: stories and tasks created or updated, questions asked, issues closed or left waiting.
