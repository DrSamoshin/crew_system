---
title: The Discount Directory
type: page
tags: [crew_system, operations, discounts, directory, channels]
sources: []
related: [_index.md, bearers.md, ../catalog/pricing.md, ../access/rights-and-roles.md, ../customers/loyalty.md, ../selling/order.md, discounts.md]
updated: 2026-09-19
stable: false
---

# The Discount Directory

Discounts come from a directory. **Nothing is typed by hand at the till** — a percentage entered
freely means any member of staff can sell at any price. An exceptional discount is a new entry in
the directory, created by the owner.

## What an entry carries

| Attribute | Values |
|---|---|
| Amount | A percentage or a sum |
| Channel | Guest, business, internal shipment |
| Condition | A customer's programme, a coupon, an accumulation, or none |
| Availability | Which rights are needed to apply it |

A bearer is not among them: the organisation carries every discount — see [bearers](bearers.md).

## A discount reduces a price, and nothing else

The three channels each have their own price on the product at the point — see
[pricing](../catalog/pricing.md). A discount is applied on top of the channel's price and is an
exception to it: a campaign, a coupon, a loyalty programme.

An earlier design used a discount to express the internal shipping price, as an entry that resolved
to a planned cost rather than to a number. It was removed when internal shipments got a price of
their own. A discount is now always a number, and the directory has no special cases.

## Who may apply which

The *availability* attribute names the rights an entry needs. Staff apply discounts at the counter,
which is why the entry rather than the person carries the restriction: a campaign that only a
manager may grant says so in the directory.
