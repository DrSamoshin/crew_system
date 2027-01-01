---
title: order_transactions
type: reference
tags: [crew_system, operations, entity, selling, payments, refunds]
sources: []
related: [_index.md, order.md, orders.md, refunds.md, ../points/points.md, ../access/users.md, ../schema.md, ../transfers/requests.md, ../transfers/shipments.md, ../economics/point-economics.md, ../economics/costs-tables.md, ../../web/sales.md]
updated: 2027-01-01
stable: false
---

# order_transactions

**The money of an order: a row for each payment and for each refund.** A payment is positive, a refund negative, and a row is never changed or deleted. What
a day, a month and a method brought is the sum of these rows. Decided 2027-01-01, as crew has it; was: a method and a day in the order itself.

| Column | Type | Notes |
|---|---|---|
| `id` | `UUID PRIMARY KEY` | |
| `order_id` | `UUID NOT NULL REFERENCES orders(id)` | |
| `point_id` | `UUID NOT NULL REFERENCES points(id)` | The point of the order, so that a day is summed without it |
| `type` | `VARCHAR(10) NOT NULL` | `payment`, `refund` |
| `amount` | `NUMERIC(10,2) NOT NULL` | Of a payment zero or more, of a refund below zero |
| `method` | `VARCHAR(20) NOT NULL` | `cash`, `card`, `transfer` |
| `occurred_on` | `DATE NOT NULL` | The point's day the money was taken or given back |
| `created_by` | `UUID REFERENCES users(id)` | Null when a device did it |
| `created_at` | `TIMESTAMPTZ NOT NULL` | |

- **Every guest's order has a payment from the moment it is written**, one of zero when a discount took everything
- **An order has one payment**, equal to its `total`. One by a [request that was paid before](../transfers/requests.md#a-guests-request) takes the day and the method of the request
- **A refund is one row**, whatever it gives back: lines, several of them, the delivery price. What came back is in the
  [refund rows of the lines](orders.md#a-refund-is-a-row-not-an-edit), and their sum is that of the transaction; a refund of nothing writes none
- **The method of a refund is how the money was given back**, and may differ from how it was paid — see [refunds](refunds.md#how-the-money-was-given-back)
- **Orders between points and to stock have none**: [nobody pays](order.md#between-points-nobody-pays) there. Nor have the refunds the system writes for a shortage
- **An order is counted** on the day of its payment

Example: 33.00 paid by card on 1 December, 8.20 of it given back in cash on the 4th.

| Day | Type | Amount | Method |
|---|---|---|---|
| 1 Dec | payment | 33.00 | card |
| 4 Dec | refund | −8.20 | cash |

**Orders written before the table** get their rows from what they hold: a payment of their total by their method on the day they were paid, and a refund for each day something was given
back, by the same method. No sum of a past day or month changes.
