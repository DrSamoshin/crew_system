---
title: Movements
type: page
tags: [crew_system, operations, stock, movements, production, shipment]
sources: []
related: [_index.md, balances.md, inventory.md, ../supply/supply.md, ../catalog/recipes.md, ../transfers/shipment-and-receipt.md, ../economics/month-close.md, ../_todo.md, ../selling/statuses.md, ../selling/order.md, ../selling/_index.md, ../catalog/recipe-lines.md, stock-movements.md, productions.md]
updated: 2026-09-19
stable: false
---

# Movements

Every change to a balance is a movement, and nothing changes a balance without one.

| Movement | Effect | Priced at |
|---|---|---|
| Supply | in | what was paid, see [supply](../supply/supply.md) |
| Production | inputs out, output in | the output takes the material cost of the inputs consumed |
| Sale | the product out, or its recipe inputs out | the batches actually walked |
| Internal receipt | out at the shipper, in at the receiver | the internal channel price |
| Write-off | out | the batches actually walked |
| Inventory adjustment | in or out | the last known price |

## Production carries materials only

A croissant on the kitchen's shelf costs what the flour and butter cost. The baker's wage and the
kitchen's rent are not inside it: they are the point's costs for the period and reach the accounts
through its profit, not through the product.

That keeps one rule for every arrival: **a product comes in at what was given for it.** Bought — the
supplier's price. Produced — the materials consumed. Received from another point — the price it was
shipped at.

## A shipment does not touch stock; the receipt does

Dispatching changes nothing. **The receipt deducts at the shipper and adds at the receiver in one
act**, at the moment the receiving point confirms the quantity.

This follows from ownership: goods in transit belong to whoever sent them, so they stay on that
point's balance until somebody accepts them — see
[shipment-and-receipt](../transfers/shipment-and-receipt.md).

Two consequences:

- **Between dispatch and receipt the shipper's balance overstates what is on its shelf.** The boxes
  are in a van and still counted at the kitchen
- **A shortage in transit stays on the shipper's balance** and surfaces at the next
  [inventory count](inventory.md): twenty are recorded, nineteen were accepted, one is neither
  anywhere nor sold

It also removes a problem at the turn of a month. A shipment leaving on the 30th and accepted on the
1st moves nothing in the old month and everything in the new one, so cost and revenue never land in
different periods.

## Nothing is reserved

A dispatched shipment leaves the goods available, so a kitchen can sell over the counter what has
already left in a van; the receipt then takes its balance negative.

The workflow rather than a lock is what prevents it: an internal order stays open until the goods
are produced and in stock, and only then is anything dispatched. Order statuses belong to the
selling block — see [_todo.md](../_todo.md).

## Write-offs carry no reason

Spoilage, breakage, a spill and a staff meal are one movement type and one line in the report. Their
economic differences are real and not modelled; if reasons are ever needed they are an attribute,
not a new movement.
