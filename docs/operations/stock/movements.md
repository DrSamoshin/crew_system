---
title: Movements
type: page
tags: [crew_system, operations, stock, movements, production, shipment]
sources: []
related: [_index.md, balances.md, inventory.md, ../supply/supply.md, ../catalog/recipes.md, ../transfers/shipment-and-receipt.md, ../economics/month-close.md, ../_todo.md, ../selling/statuses.md, ../selling/order.md, ../selling/_index.md, ../catalog/recipe-lines.md, stock-movements.md, ../catalog/pricing.md, conversion.md, ../catalog/consumables.md]
updated: 2026-12-30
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
| [Conversion](conversion.md) | one ingredient out, another in | the batches walked; what comes in takes their sum |
| Conversion cancelled | the second out, the first in | what the conversion moved them at |
| Guest's order | the product out, or its recipe's ingredients out; its [consumables](../catalog/consumables.md) out | the batches walked |
| Consumables of what a workshop makes | out | the batches walked; not in the product's sum |
| Order of the type Shipment | ingredients out and the made product in, then all its goods out | as an order to stock; the goods by the batches walked |
| Shipment accepted by a point | in at the receiver | the sum the order was completed at: the internal price, or cost when there is none |
| Refund with goods returned | in | the [last price](balances.md#the-last-price), see [refunds](../selling/refunds.md#whether-goods-come-back-is-a-flag) |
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
- **Goods handed over leave with the order**, on the day it is completed, together with its income. A
  [shipment](../transfers/shipment-and-receipt.md) takes nothing more from the sender; accepting it brings the goods into the
  receiver's stock. Decided 2026-12-28
- **A shortage on the way is lost to the sender.** Twenty were sent and nineteen accepted: the twentieth has left stock and
  its income is refunded; found after all, it comes back with the next count

An order completed on the 30th and accepted on the 1st therefore has its cost and its income in the old month, and the
goods at the receiver in the new one.

## The day of a movement

Every movement has a day, the point's own. A supply, an order to stock and a conversion may be dated earlier than
today — a delivery entered in the evening of the next day — and never later.

**Nothing is dated before the day of a product's last count.** The count has already found those goods and
written them as its difference; entering them again would count them twice. It is refused with the date
of the count named. Decided 2026-12-27.
