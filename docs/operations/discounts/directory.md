---
title: The Discount Directory
type: page
tags: [crew_system, operations, discounts, directory, channels]
sources: []
related: [_index.md, bearers.md, ../catalog/pricing.md, ../access/rights-and-roles.md, ../customers/loyalty.md, ../selling/order.md, discounts.md, ../../web/organisation.md, ../../web/sales.md]
updated: 2026-12-31
stable: false
---

# The Discount Directory

Discounts come from a directory. **Nothing is typed by hand at the till** — a percentage entered
freely means any member of staff can sell at any price. An exceptional discount is a new entry in
the directory, created by the owner.

## What an entry carries

**Built with sales, decided 2026-12-30: a name and a percentage or a sum.** The list is kept in the organisation's settings with
`settings.edit`; choosing from it is part of selling and needs `sales.edit` at the point, nothing more. A discount that was used
is hidden, not deleted.

- **On a line** a percentage or a sum is taken off the line, never below zero
- **On the whole order** a percentage goes to every line; a sum is spread over the lines in proportion to their totals, the
  last line taking the rest of the rounding
- **One discount per line**: a new one replaces the old one
- **The order keeps** the name and the money taken off, so a later change of the list moves nothing already sold

What an entry gains later:

| Attribute | Values |
|---|---|
| Channel | Guest, business |
| Condition | A customer's programme, a coupon, an accumulation, or none |
| Availability | Which rights are needed to apply it |

Who pays is not among them: a discount lowers the revenue where it was given — see [where it is counted](bearers.md).

## A discount reduces a price, and nothing else

A product has an external price at the point — see [pricing](../catalog/pricing.md). A discount is applied to it and is an
exception to it: a campaign, a coupon, a loyalty programme.

An earlier design used a discount to express the internal shipping price, as an entry that resolved
to a planned cost rather than to a number. It was removed when internal shipments got a price of
their own. A discount is now always a number, and the directory has no special cases.

## Who may apply which

Not built with sales: whoever sells applies any discount of the list. Later the *availability* attribute names the rights an entry needs. Staff apply discounts at the counter,
which is why the entry rather than the person carries the restriction: a campaign that only a
manager may grant says so in the directory.
