---
title: Identification
type: page
tags: [crew_system, operations, customers, identification, sale]
sources: []
related: [_index.md, loyalty.md, cabinet.md, ../access/authentication.md, ../organisation/tenancy.md, ../selling/order.md, ../_todo.md, ../access/users.md, ../../configuration.md, loyalty-programmes.md, ../selling/orders.md]
updated: 2026-09-20
stable: false
---

# Identification

## One event, not two

A purchase seen by a guest and a sale seen by a point are **the same event from two sides**.

Modelling them as two records to be reconciled produces a permanent discrepancy problem — present on
one side, missing on the other, and a reconciliation that never ends. Modelled as one, the sale is
recorded once, optionally carries a customer, and the cabinet reads that customer's sales. There is
nothing to synchronise.

## The counter shows a link, and the guest scans it

Inverted from the usual arrangement. Instead of a guest presenting a code for the till to read, the
till shows a link to the order and the guest reads it with their own telephone.

What that buys:

- **No scanner at a counter.** A screen is enough, and every till already has one
- **Staff never touch customer identity.** There is nobody to look up and nothing to get wrong
- **A stranger becomes a customer without anybody helping.** Scanning leads to sign-in and then
  straight to attachment, so the first order is already in the history of an account that did not
  exist a minute earlier

**The link is single-use and short-lived** — the same shape as the connection code a tablet is set
up with, see [authentication](../access/authentication.md). Otherwise anyone who photographs the
screen takes the order: they would see what was bought and collect the stamp.

## It is the only way

There is no customer code to present, no telephone number to type at the counter and no search. A
guest who does not scan is simply not identified, which is the ordinary case for most orders.

## Timing, and what attaching can still change

| Attached | Effect |
|---|---|
| Before the order is completed | Discounts apply and the total changes |
| After completion | History and stamps only; no money moves |

The difference is the standing rule that a completed order is not edited. Whether a discount ought
to reach back into a completed order is open — see [_todo.md](../_todo.md).

**Staff never wait.** Completing an order without attachment is normal, and a guest who scans
afterwards still collects the stamp.

## A customer belongs above the tenant

One identity across every business using Crew System, exactly as a member of staff has one — see
[tenancy](../organisation/tenancy.md). Participation in a programme is a separate record per
organisation, so stamps collected in one network mean nothing in another.

**The platform holds the identity and the organisation holds the relationship.** An organisation
sees the customers who have bought from it and no others. Worth saying plainly, because a coffee
business regards its customer list as an asset: it keeps that list, it simply does not own the
person.
