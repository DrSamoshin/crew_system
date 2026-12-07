---
title: The Customer Cabinet
type: page
tags: [crew_system, operations, customers, web, cabinet]
sources: []
related: [_index.md, identification.md, loyalty.md, ../access/authentication.md, ../overview/concept.md, ../selling/statuses.md, ../_todo.md]
updated: 2026-09-20
stable: false
---

# The Customer Cabinet

**A web page, not an application.** A guest signs in with Google or Apple and finds:

- purchase history
- stamps and how far along they are
- coupons available to them

## One cabinet, under Crew's name

There is **one** cabinet for every network, carrying Crew's brand and nobody else's. A guest with one
account sees purchases from every business they buy from in one place, which is what one identity
above the tenant was for.

Per-network branding was considered twice and dropped both times: first a separate application per
business, then colours and a mark inside one. Neither is built. A business does not get its name in
a guest's browser, and that is a property of the product rather than a feature awaiting work.

## Why the web and not a store

A native application costs a build, a store listing, a release cycle and a support line. A page
costs none of that, and it fits how a guest arrives: standing at a counter with a telephone,
scanning a link. Asking them to install something first would lose most of them.

## It does not place orders

Ordering ahead was deferred on payments, not on architecture — an order placed from a telephone
would be the same order created from another device, arriving at the point as *open*. What it waits
on is a payment provider, a pickup time on the order, and the point being able to refuse after
assembly — see [statuses](../selling/statuses.md#cancellation-stops-only-at-the-first-step).

## Attaching an order is the way in

There is no registration step of its own. A stranger scans the link a till shows them, lands on
sign-in, and comes out with an account and their first order already attached — see
[identification](identification.md).
