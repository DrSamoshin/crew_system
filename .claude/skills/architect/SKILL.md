---
name: architect
description: Checks the whole system for performance, the shape of its tables and its architecture - slow queries, missing indexes, work that grows with the history, departures from docs/architecture.md - and writes each finding as a draft task. Changes nothing. Run locally by the owner, never in the nightly cycle.
disable-model-invocation: true
---

# /architect

The system as a whole, where the reviewer sees one change. Read `CLAUDE.md` first; its rules apply.
`R=repos/DrSamoshin/crew_system` below. You change no code, no schema and no setting of the database:
every finding becomes a task in `status:draft`, and the owner approves it in `/review`.

With an argument (`/architect economics`) check that area only, in the same order.

## Rules for Production

**Access is not set up yet.** Until this section names a way in, check the code alone and do not look for
another way. The rules below hold from the day it is there:

- **Only as the database user made for this skill**, which can only read. Never use `scripts/port-forward.sh`
  of the infra repository: it prints passwords. Never read or print a password.
- **Statistics and plans, never rows.** Read the system views, counts and `EXPLAIN`. Do not select
  business data: names, sums, emails, tokens.
- **Only `SELECT` under `EXPLAIN ANALYZE`**: it runs the query. Run plain `EXPLAIN` first, and `ANALYZE`
  only when the plan does not settle it, one query at a time. The database has one processor.
- **A call that is refused is reported, not worked around.**

**This repository is public, and so are its issues.** A task has durations, counts of calls and the shape of
a plan. It has no values from filters, no identifiers, no sums, no numbers of orders or customers.

## 1. Prepare

```bash
test -z "$(git status --porcelain)" && git fetch origin && git checkout --detach origin/main
```

If the working tree has local changes, stop and report; do not stash. At the end return to the branch you
came from.

Read `docs/architecture.md`, `docs/operations/schema.md` and `docs/deployment.md`. What they decide is not a
finding.

Read the earlier findings, closed ones too; each starts with `**Architect**`:

```bash
gh api --paginate "$R/issues?state=all&per_page=100" \
  --jq '.[] | select(.pull_request == null) | select((.body // "") | startswith("**Architect**")) | {number, state, state_reason, title}'
```

An open one is not written again. One closed as `not_planned` was refused: raise it only with new evidence,
and say what is new.

## 2. Measure

With access: run `stats.sql` of this skill's folder. It answers since when statistics are kept, which queries
took the most time, which are the slowest on average, the tables with their size and full reads, indexes never
used, and foreign keys without an index. Statistics count from the last reset: an index unused for two days
proves nothing.

**Without access** go on with the code alone, and say first in the summary that nothing was measured.

For a slow query find its text in `backend/queries/` by its shape, then its plan. `pg_stat_statements` keeps
`$1` in place of values, and a plan without values is enough to begin with:

```sql
EXPLAIN (GENERIC_PLAN) SELECT ...;
```

## 3. Read the Code

Everything in `backend/queries/` and `backend/migrations/`, then `backend/internal/`, then how `web/src/`
asks for data.

**Queries**
- A condition or a join on a column no index leads with. PostgreSQL makes no index for a foreign key
- Work over the whole history for an answer about a day or a month: a subquery that groups a table before the
  dates limit it
- A query in a loop; a screen that asks many times for what one request could answer
- A list with no limit

**Tables**
- What the code assumes and the database does not hold: `NOT NULL`, `UNIQUE`, `CHECK`, a foreign key
- One fact in two places that can part; a type that loses precision, a float for money above all
- A row reachable without its organisation: isolation is a predicate on every query

**Architecture**
- Departures from `docs/architecture.md`: layers, dependencies, the contract, where logic lives
- The same rule calculated in two places, in the server and in the web above all
- Reading and then writing without a lock where two people may do it at once; a transaction that is missing
  or too long
- A package that knows too much of another; a file that grew into several

**Growth** — take ten times the orders and five times the points, and name what breaks first.

## 4. Check Each Finding

Try to refute it before you write it: another migration that adds the index, a constraint that covers the
case, a page in `docs/` that decides it, a table that will always have twenty rows. Read the migrations to the
last one: a later one may have changed what an earlier one made.

Keep what changes something for the user, the data or the next change of the code. Taste is not a finding.
Finding nothing is a result.

Each one is **measured** or **read from the code**; never write the second as the first.

**A departure of the code is a task; a doubt about the documentation is not.** When evidence speaks against a
decision in `docs/`, or a finding needs one that is not there, tell the owner in the chat: it goes to a session
in my_docs.

## 5. Write the Tasks

One task per finding, or one for several that a single change fixes: the indexes of one feature are one task.
At most seven a run, the most harmful first; the rest are named in the summary.

Labels: `status:draft`, a priority, and a type: `type:bug` when an answer can be wrong, `type:migration` when a
migration changes or removes something, otherwise `type:chore`. Priority: `p1` when users feel it now or data
can be wrong, otherwise `p2`. Never `status:ready`.

```bash
gh api -X POST "$R/issues" -f title="<area>: <what is wrong>" -F body=@<file> \
  -f "labels[]=status:draft" -f "labels[]=<type>" -f "labels[]=<priority>"
```

```markdown
**Architect**

## Goal
What is wrong, where (`<file>:<line>`), and what it leads to now and with growth.

## Evidence
Measured: <duration, calls, the shape of the plan>. Or: read from the code, not measured.

## Solution
What to change, and why this rather than the nearest alternative.

## Acceptance criteria
- [ ] Testable statement. For a query: its answer stays the same, and its plan no longer reads the whole of <table>

## Escalation list
What approving this approves: a migration (what it adds, whether it locks a table while it runs), a dependency, the API. Or: nothing.

## Links
Docs: [<page>.md](https://github.com/DrSamoshin/crew_system/blob/main/docs/<path>.md)
```

Building an index locks writes to its table. Say whether that matters at the table's size, or propose
`CREATE INDEX CONCURRENTLY`, which goose runs only in a migration marked `-- +goose NO TRANSACTION`.

## Summary

To the owner in the chat, in their language: whether production was measured and since when; the findings, the
most harmful first, each in a sentence with a link to its task; doubts about the documentation; what was not
checked. They approve with `/review`.
