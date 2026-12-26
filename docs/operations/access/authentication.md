---
title: Authentication
type: page
tags: [crew_system, operations, access, authentication, oauth, devices]
sources: []
related: [claude.md, _index.md, rights-and-roles.md, sessions.md, users.md, employees.md, ../organisation/tenancy.md, ../customers/identification.md, ../selling/order.md, ../_todo.md, ../staff/timesheet.md, ../../configuration.md, ../customers/cabinet.md, ../customers/_index.md, ../stock/stock-movements.md, audit.md, ../../architecture.md, ../../web/sign-in.md]
updated: 2026-12-26
stable: false
---

# Authentication

Three subjects prove who they are, and they are different kinds of thing: a person, a device
standing at a counter, and a guest. Crew System authenticates all three itself rather than borrowing
a platform to do it — a separate deployment that leans on somebody else's sign-in is not separate.

## A person

**OAuth with Google and Apple. No passwords.** Not storing a password is cheaper than storing one
properly, and recovery, complexity rules and the consequences of a leak belong to the provider.

**A provider is on when its credentials are configured.** Each of the two is offered only when its
values are set, and the application refuses to start only when neither is. A local run has Google
alone: Apple returns only to an HTTPS address it has registered, never to `localhost`, and needs a
paid developer account. This is configuration, not a development switch — production runs both.
Decided 2026-12-15 — see [configuration](../../configuration.md#what-is-configured-so-far)

Signing in produces a **[user](users.md)**, who exists above the tenant — see
[tenancy](../organisation/tenancy.md). Which organisation they are acting in is a second step,
skipped when they are an [employee](employees.md) of one, and **every request afterwards runs inside
exactly one organisation, as that employee**. The model always has the step even when the interface
hides it, because a person working for two businesses — one user, two employees — is a case it was
built for.

**The organisation travels in the path** of each request, `/v1/orgs/{org_id}/...`, not in the token
and not in the session. Decided 2026-12-13 — see [architecture](../../architecture.md#api).

**The access token is a signed JWT carrying only the user**, valid for **60 minutes** by default, set
in [configuration](../../configuration.md#what-is-configured-so-far). Decided 2026-12-13. It
holds no organisation and no rights: those are loaded on every request, so a revoked role is gone
from the next request rather than when the token expires. The refresh token is what lasts — see
[sessions](sessions.md#sessions). Signing out revokes the refresh token; the access token lives out
its minutes with nothing in it to misuse.

**Where the web keeps them.** The access token lives in the page's memory and is lost with the tab.
The refresh token — **30 days** by default, renewed with every use — is an `HttpOnly`, `Secure`,
`SameSite=Strict` cookie scoped to the refresh path: script on the page cannot read it, and no other
site can send it. The web and the API share one host, so the cookie needs nothing more. Decided
2026-12-13.

### The sign-in flow

**A server-side authorization-code flow**, as crew does it. Decided 2026-12-13.

0. `GET /v1/auth/providers`, public and without a token, returns the providers that are on —
   `["google"]` on a local run. The sign-in, invitation and registration pages read it and show a
   button for each; a provider that is off answers `/v1/auth/{provider}` as an unknown one. Decided
   2026-12-15
1. `GET /v1/auth/{provider}` (`google` or `apple`) redirects the browser to the provider, with a
   **signed `state`**, a **PKCE** challenge and an OIDC **`nonce`**
2. The provider returns to `/v1/auth/{provider}/callback` — `GET` for Google, a cross-site `POST`
   (`form_post`) for Apple. The server checks the `state`, exchanges the code with the PKCE verifier,
   verifies the ID token against the provider's keys and its `nonce`, finds or creates the user,
   sets the refresh cookie and redirects to `/` — or to the invitation or registration page the
   sign-in started from
3. The page asks the refresh endpoint for its first access token. **The refresh endpoint is the only
   place an access token is issued**; no token ever travels in a URL

- **The `state` is signed, not stored in a cookie**: an HMAC over the provider, the page to return to,
  a random value and the time, valid **10 minutes**. The PKCE verifier and the `nonce` are derived
  from it with the same key, so the callback recomputes them and nothing is stored between the two
  requests. A signed value survives Apple's
  cross-site `POST`, which a `SameSite=Strict` cookie would not; nothing has to be relaxed to
  `SameSite=None`. The signing key is required configuration with no default
- **PKCE and `nonce`** are used with both providers — crew used neither
- **A failed callback redirects with a code, never shows text.** When the `state` has expired or is
  not valid, the provider did not confirm the sign-in, or recording it failed, the server redirects
  to `/sign-in?error=<code>` — or back to the invitation or registration page the sign-in started
  from, with the same parameter. The page shows the sentence in its language above the buttons, so
  the person can try again at once. The callback is a browser navigation, so a JSON answer would
  leave the person on a bare code. Decided 2026-12-19 — see the web's
  [languages](../../web/languages.md#errors-from-the-server)
- **The pages a sign-in returns to are a fixed list**: `/`, an invitation, a registration and
  [Claude's consent page](../../web/claude.md#consent) with the query Claude opened it with. Nothing
  else is accepted, and never an address outside the site. A failed sign-in from the consent page
  ends on `/sign-in` with its code, and the next attempt still leads back to the consent. Decided
  2026-12-26
- **An email counts only when the provider says it is verified.** It is never used to match a user —
  see [users](users.md)
- **Apple sends the person's name only on the first sign-in.** It is read then and stored as the user's `display_name`;
  crew lost it

## A point device

A tablet at a counter is shared, and several people pass through it in a day. Asking each of them to
sign in before a sale is not workable, so the device is a subject in its own right.

- **`sub = device:<uuid>`.** The prefix keeps a device from ever parsing as a person, whose subject
  is a bare UUID. A device belongs to one point
- **Obtained by a connection code.** A person holding the right asks for one in the web; it is six
  digits, short-lived, single-use and rate-limited, and is typed into the tablet, which exchanges it
  for access
- **Access refreshes with rotation** — one use, then invalid
- **A point may have several devices, each with its own rights.** A device holds a device role,
  defined by the organisation and limited to `point.*` rights — see
  [rights-and-roles](rights-and-roles.md#devices). Decided 2026-11-19

The shape is taken from `crew_auth`'s device grant, which solved the same problem for the same kind
of tablet.

### Revocation works both ways

A device can end its own session, and **a person holding the right can revoke a device from the
web**.

The second is a deliberate departure. The original design allowed only the first, so that one
counter could not sign another out — but a tablet that has been lost is exactly the case the first
cannot answer, because whoever took it holds the token.

### Who was at the counter

**An action on a device records the device and the time, not a shift.** Shifts are loosely coupled
to actions: when the question is who was working when a refund was made, a report intersects the
action's time with the shift's assignments at that point — see
[timesheet](../staff/timesheet.md#actions-at-a-counter-carry-no-shift). Decided 2026-11-20.

The [audit log](audit.md) is what controls a counter: who refunded, who wrote off, who confirmed a receipt.

**An action that needs a specific person** identifies them on the spot — by their telephone, a PIN
or a tag — and runs with that person's rights rather than the device's. Which actions, and which
method, are open — see [_todo.md](../_todo.md).

## A guest

**OAuth, in a web cabinet.** There is no native application — see
[cabinet](../customers/cabinet.md).

A guest is never identified by the counter. The till shows a link to the order, the guest scans it,
and attachment happens on their own telephone — see
[identification](../customers/identification.md).
