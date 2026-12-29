---
title: Inventory
type: page
tags: [crew_system, operations, stock, inventory, rights]
sources: []
related: [_index.md, balances.md, movements.md, ../access/rights-and-roles.md, ../economics/month-close.md, ../selling/refunds.md, ../supply/supply.md, ../supply/_index.md, stock-movements.md, inventories.md, ../access/audit.md, ../catalog/recipes.md, ../transfers/shipment-and-receipt.md, ../economics/costs.md, ../../web/stock.md, conversion.md]
updated: 2026-12-29
stable: false
---

# Inventory

A count of what is really there. The difference from the balance is written as a movement in or out:
a surplus is stock arriving, a shortage is stock leaving.

**Until guests' orders exist, a count is how a coffee shop's consumption is known.** What was there, plus
what came, less what is left, is what was used since the last count. Decided 2026-12-26.

**A point counts whenever it wants**, any day and as often as it likes; nothing in the system asks for the end of
a month. The difference belongs to the month of the count's day, so the closer a count is to the end of a
month, the closer that month's ingredients are to the truth. Decided 2026-12-27.

## How it goes

Decided 2026-12-27:

1. **Somebody with the right starts a count** at a point: the whole stock or one category, and for which
   day — today, or an earlier one when December is counted on the morning of 1 January
2. **They enter what they found, without seeing what should be there.** The balance and the difference appear
   beside a product only once its quantity is entered: a figure already on the screen is copied rather than
   counted. The count is saved as it goes and can be continued on another device
3. **They apply it**, seeing how many products were left empty and, with `prices.view`, the sum of the shortages and of
   the surpluses. The movements are written on
   the day of the count

**One person counts and applies.** There is no second person who approves: the right itself is the
control, and the count is in the [audit log](../access/audit.md).

- **A product left empty is not touched.** Zero is entered as zero. Before applying, the screen says how
  many were left empty
- **One open count at a point at a time.** It may be deleted while it is not applied
- **A count for today compares with the balance of the moment the quantity was entered**, so what comes or goes
  later that day is not a difference
- **A balance of a past day is what the movements up to it add up to**; what happened after the day stays on
  top
- **An applied count is not edited.** A mistake in it is corrected by another count

## What the difference costs

- **A shortage** goes out by batches, oldest first, at cost — see
  [balances](balances.md#deduction-walks-batches-oldest-first)
- **A surplus** comes in at the [last price](balances.md#the-last-price)
- **A product with no price at this point** asks for one. This is how opening balances are entered: the first
  count of a new point is its opening stock. **Whoever counts types it**, with `inventory.edit` and no right to prices,
  as in a supply, and sees no other price. Decided 2026-12-27

An opening balance is not a surplus of the month: a product's first arrival by a count is shown in the
report apart from the differences. A count shows it apart too: the difference and the surpluses leave openings out,
and "Opening stock" is a sum of its own, the only one shown for a count that holds nothing else.

## Goods in open shipments

What a shipment holds left the stock when its order was completed. What is **ready** still stands on the shelf and is not
to be counted: the screen names the quantity under the product, so a box waiting for the van is not a surplus. What is **on
the way** is neither in the balance nor on the shelf. Decided 2026-12-28.

## What it is used for

- the consumption of a month, before guests' orders exist and beside them after
- clearing a negative balance
- finding what was spoilt, spilt, eaten or lost on the way
