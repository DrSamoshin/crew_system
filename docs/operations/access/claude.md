---
title: Claude
type: page
tags: [crew_system, operations, access, claude, mcp, oauth]
sources: []
related: [_index.md, authentication.md, sessions.md, rights-and-roles.md, visibility.md, audit.md, ../schema.md, ../../architecture.md, ../../first-feature.md, ../../web/claude.md]
updated: 2026-12-26
stable: false
---

# Claude

A user connects Claude and asks about their organisation in plain words: who works on Saturday, what
Gedimino 12 cost in November. Decided 2026-12-25, being
built since 2026-12-26 — see [first-feature](../../first-feature.md#in-scope).

- **An MCP server inside the application**, at `/mcp` — not a program to install and not a service of its
  own. It calls the same services as the API, so rights and figures are always those of the web
- **For every user, under their own rights.** Claude sees what the user sees in an organisation, pay
  included, and nothing beyond it. The platform's administration and the audit log are not offered
- **It only reads.** There is no tool that changes anything, and the token it holds is refused
  everywhere but `/mcp`

## Who may connect

**A right of its own, `claude`**, view only, on the organisation and on a point, because data leaves
for a service outside and that is the owner's decision. The Owner holds it from the start; every
other role gets it in the role editor.

- **Held in any role in an organisation, it opens that organisation** to the user's Claude: whatever
  their other rights show them, no wider and no narrower
- **An organisation where the user does not hold it is not there for Claude**, even its name
- **Only the user's roles in the organisation count.** Rights of a platform role, such as the
  Administrator's, never reach Claude, though the web shows what they open. Decided 2026-12-26
- Rights are loaded on every request, as everywhere: a right taken away works from the next question

## Connecting

Claude is an outside application, and Crew System authorises it with OAuth 2.1 — the first such
authorisation it gives.

1. The user adds the address `https://app.crewservices.org/mcp` in Claude as a connector
2. Claude finds the authorisation server and opens `/oauth/authorize` in the browser. A user not
   signed in signs in first, [as always](authentication.md#the-sign-in-flow)
3. The [consent page](../../web/claude.md#consent) names the application, the address it returns to
   and the organisations it will read. Allow creates the connection; Cancel returns with a refusal
4. Claude exchanges the code for tokens and connects

What the server follows:

| Matter | Rule |
|---|---|
| Discovery | An unauthorised request to `/mcp` answers 401 with the address of `/.well-known/oauth-protected-resource`; the authorisation server is described at `/.well-known/oauth-authorization-server` |
| The application | Identified by its published metadata document (CIMD), no secret and no registration. **Only documents on `claude.ai` and `claude.com` are accepted**: nobody else can ask for consent, and the server fetches no address a stranger gives it |
| Return address | Exactly one of the document's. For `localhost` and `127.0.0.1`, which Claude Code uses, any port |
| Proof | PKCE with S256, always. The code is used once and lives a minute |
| The token's reach | Issued for `/mcp` and checked there. The API refuses it, and `/mcp` refuses a token of the web |
| Access token | 60 minutes, as the web's. It names the connection, which is checked on every request |
| Refresh token | 30 days, rotated with every use, stored as a hash. An unused connection ends by itself. **One already used, presented again, revokes the connection**: it is either stolen or refreshed twice at once, and the user connects again |

- **Connecting the same application again replaces its earlier connection**: Allow revokes the user's
  connections with the same `client_id` and creates a new one, since Claude holds only the new
  tokens. One user therefore has one Claude and one Claude Code at a time. Decided 2026-12-26
- **A connection whose code was never exchanged is not a connection yet**: it ends with its code, is
  shown nowhere and reads nothing. Decided 2026-12-26

## Disconnecting

- **The user** disconnects Claude in their own menu: the connection is revoked and the next question
  is refused
- **Whoever holds `staff.edit`** disconnects an employee's Claude from the organisation, on the
  employee's card, as they unlink an account: it is closed to every connection the employee has, the
  Claude application and Claude Code alike. The connections stay for the user's other
  organisations. To keep a person from connecting again, the right is taken away
- **A connection left with no organisation is revoked**, and recorded as `claudeDisconnected`: it reads
  nothing. Decided 2026-12-26
- **Dismissing an employee** or unlinking their user closes the organisation to their Claude, since
  no right is left
- Signing out of the web does not disconnect Claude

**Connecting and disconnecting are in the [audit log](audit.md)**, one record for each organisation the
connection reads, so that it is found by the organisation. Connecting is recorded at Allow. A
connection ended by connecting again or by a token used twice is recorded as `claudeDisconnected`, an
action of its own, so that it is told from a person pressing Disconnect. A question is not recorded, as no reading is. Decided 2026-12-26.

## What Claude can ask

One tool for each reading, marked read-only. All take the organisation when the user has more than
one there.

| Tool | Answers |
|---|---|
| `list_organisations` | The organisations open to this connection |
| `list_points` | Points, their hours and working period |
| `list_employees`, `get_employee` | Employees and their roles; pay with `payroll.view` |
| `list_roles` | Roles and their rights |
| `get_schedule` | A week of all points or of one |
| `get_calendar` | An employee's month: shifts, absences, events |
| `get_vacation_balance` | An employee's balance |
| `get_payroll` | A month's payroll by point and by employee |
| `get_employee_payroll` | An employee's calculation for a month |
| `get_month_report` | What a month cost: by point and by category, before and after the shared costs |
| `list_costs` | The costs that reach a month, by point and category |
| `list_equipment`, `get_equipment` | Equipment, where it stands, its write-off and the costs that name it |
| `get_my_calendar`, `get_my_payroll` | The user's own, with no other right |

- **Each tool needs the right its screen needs** and shows what that screen shows: the month report
  without `payroll.view` comes without labour, and says so
- **An employee comes without their email and without an invitation's link or code**: Claude hears only
  that an account is linked or an invitation is pending. The link is a key to the account, and
  neither is needed to answer about work. Decided 2026-12-26
- **The week of all points is read by the timezone Claude names, UTC when it names none**; every shift
  carries its own point's timezone either way. Decided 2026-12-26
- **An answer is a bounded piece** — a week, a month, one employee — because Claude cuts a long one. A
  list longer than 100 rows comes in pages
- **Amounts, dates and names are given as stored**: a decimal with its currency, a date as
  `YYYY-MM-DD`, a time with its point's timezone. Claude answers in the language of the question
- **A refusal is a sentence**, not only a code: Claude has to explain it to the user
- Built with the official Go SDK, `github.com/modelcontextprotocol/go-sdk`

## Tables

### `connections`

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `user_id` | `UUID NOT NULL REFERENCES users(id)` | |
| `client_id` | `VARCHAR(255) NOT NULL` | The address of the application's document |
| `client_name` | `VARCHAR(100) NOT NULL` | "Claude", "Claude Code" — as the document names it |
| `refresh_hash` | `VARCHAR(64)` | Null until the code is exchanged |
| `previous_refresh_hash` | `VARCHAR(64)` | The token before it; presented again, it revokes the connection |
| `expires_at` | `TIMESTAMPTZ NOT NULL` | The code's own expiry until it is exchanged, then 30 days on with every refresh |
| `last_used_at` | `TIMESTAMPTZ` | |
| `revoked_at` | `TIMESTAMPTZ` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

A user may have several, one for each application: Claude and Claude Code each connect on their own.

### `connection_organisations`

| Column | Type | Notes |
|---|---|---|
| `connection_id` | `UUID NOT NULL REFERENCES connections(id)` | |
| `org_id` | `UUID NOT NULL REFERENCES organisations(id)` | |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

Primary key `(connection_id, org_id)`. The rows are the organisations shown on the consent page. One
the user joins later is opened by connecting again.

### `authorisation_codes`

| Column | Type | Notes |
|---|---|---|
| `code_hash` | `VARCHAR(64) PRIMARY KEY` | |
| `connection_id` | `UUID NOT NULL REFERENCES connections(id)` | |
| `redirect_uri` | `VARCHAR(500) NOT NULL` | |
| `code_challenge` | `VARCHAR(128) NOT NULL` | |
| `expires_at` | `TIMESTAMPTZ NOT NULL` | A minute |
| `used_at` | `TIMESTAMPTZ` | |

A code used twice revokes its connection.
