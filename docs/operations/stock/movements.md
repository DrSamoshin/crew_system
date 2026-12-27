---
title: Movements
type: page
tags: [crew_system, operations, stock, movements, production, shipment]
sources: []
related: [_index.md, balances.md, inventory.md, ../supply/supply.md, ../catalog/recipes.md, ../transfers/shipment-and-receipt.md, ../economics/month-close.md, ../_todo.md, ../selling/statuses.md, ../selling/order.md, ../selling/_index.md, ../catalog/recipe-lines.md, stock-movements.md, ../catalog/pricing.md]
updated: 2026-12-27
stable: false
---

# Movements

Every change to a balance is a movement, and nothing changes a balance without one.

| Movement | Effect | Priced at |
|---|---|---|
| Supply | in | what was paid, see [supply](../supply/supply.md) |
| Supply cancelled | out | what that supply was priced at, see [supply](../supply/supply.md#a-mistake-in-a-supply) |
| Order to stock | ingredients out, the product in | the batches walked; the product takes their sum |
| Order to stock cancelled | the product out, ingredients in | what the order moved them at, see [order](../selling/order.md#cancelling-a-completed-order-to-stock) |
| Guest's order | the product out, or its recipe's ingredients out | the batches walked |
| Shipment accepted by a point | out at the sender, in at the receiver | out at cost; in at the internal price, or at cost when there is none |
| Delivery to a guest | out | the batches walked |
| Count | in or out | out by the batches walked, in at the [last price](balances.md#the-last-price) |

**There is no write-off by hand.** Spoilage, a spill and a staff meal are found by the next
[count](inventory.md) as a difference. Decided 2026-12-26; it can be added when the difference turns out to
hide too much.

## Made goods carry materials only

A croissant on the kitchen's shelf costs what the flour, the butter and the box cost. The baker's wage
and the kitchen's rent are not inside it: they are the point's costs for the period and reach the
accounts through its profit, not through the product.

That keeps one rule for every arrival: **a product comes in at what was given for it.** Bought — what
was paid. Made — the ingredients taken. Received from another point — the price it was shipped at.

## Stock moves when the work is finished

- **An order writes off when it is completed**, not when it is opened: an open order has taken nothing,
  and cancelling it returns nothing. Decided 2026-12-27
- **A shipment moves stock when it is accepted**: out at the sender and in at the receiver in one act.
  Until then the goods belong to whoever sent them and are held by a
  [reserve](balances.md#on-hand-reserved-available), so nobody promises them twice
- **A shortage on the way stays with the sender.** Twenty were sent and nineteen accepted: one returns
  from the reserve to the sender's balance, and the next count finds it missing

A shipment leaving on the 30th and accepted on the 1st therefore moves nothing in the old month and
everything in the new one, so cost and profit never land in different periods.

## The day of a movement

Every movement has a day, the point's own. A supply and an order to stock may be dated earlier than
today — a delivery entered in the evening of the next day — and never later.

**Nothing is dated before the day of a product's last count.** The count has already found those goods and
written them as its difference; entering them again would count them twice. It is refused with the date
of the count named. Decided 2026-12-27.
