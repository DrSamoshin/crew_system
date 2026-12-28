---
title: Balances and Batches
type: page
tags: [crew_system, operations, stock, batches, fifo, negative]
sources: []
related: [_index.md, movements.md, inventory.md, ../catalog/product.md, ../catalog/units.md, ../economics/month-close.md, ../supply/supply.md, ../access/rights-and-roles.md, ../selling/refunds.md, ../catalog/products.md, ../supply/_index.md, stock-balances.md, ../selling/order.md, ../transfers/shipment-and-receipt.md, ../transfers/requests.md, ../../web/stock.md]
updated: 2026-12-27
stable: false
---

# Balances and Batches

## A batch

Stock is kept **per point, per product, per price**. That triple is a batch, and the price being
part of its identity is what lets a deduction be costed rather than only counted.

Quantity is in the product's base unit — see [units](../catalog/units.md).

- Supplying at a price that already has a batch **tops that batch up**
- Supplying at a new price **creates a batch**
- Two batches of one product at one point never share a price; equal prices merge
- **What was made at the point carries a second figure, its internal price** — see
  [pricing](../catalog/pricing.md#the-internal-price-travels-with-the-goods). It is part of the batch's
  identity too

## Deduction walks batches, oldest first

1. Load the point's batches for the product, oldest first — by when the batch was created
2. Each batch contributes what it can; one consumed exactly or beyond contributes everything and its
   row is removed, except the batch that holds the [last price](#the-last-price): it stays at zero, and an empty batch
   is passed over
3. **The last batch takes whatever remains and is allowed to go negative**
4. What comes back is a list of quantity and price actually taken — the basis of every cost figure

## On hand, reserved, available

Three figures of a product at a point. Decided 2026-12-27:

| Figure | What it is |
|---|---|
| **On hand** | The sum of its batches |
| **Reserved** | What open [shipments](../transfers/shipment-and-receipt.md) from this point hold, ready or on the way, and what open [orders for a request](../selling/order.md#an-order-for-a-request) take from stock |
| **Available** | On hand less reserved |

- **A reserve appears with the order for a request**, passes to its shipment when the order is completed, and ends when the
  shipment is accepted, delivered or cancelled. A shipment without an order reserves from the start
- **It is a quantity only.** What the goods cost is known when they leave, by batches
- **Nothing more than available can be put into a shipment.** Goods that do not exist cannot be sent
- **The reserve is calculated from the open orders and shipments** and has no table of its own: a second record of the same
  quantity could disagree with the first. The stock screen shows it, and which orders and shipments hold it

## A shortage warns and never blocks making or selling

A barista sells a cappuccino whose milk has not been entered yet. The sale goes through and the
balance goes below zero: a till cannot turn a guest away over paperwork. The same holds for an
order to stock. Whoever completes it sees what is short, or taken from a reserve, and completes it all
the same. Decided 2026-12-27.

Clearing it is a supply or a [count](inventory.md). Negative balances are shown first in the stock, and
**a negative balance blocks the [month close](../economics/month-close.md)** once it exists.

**A supply into a negative batch overwrites its price.** The negative is a debt and the supply is
what pays it, priced at what was actually paid, whatever the old figure was.

## Cost is zero only before the first arrival

If a product at a point has **never** had a batch, a deduction creates one at a price of zero and takes
it below zero; the first supply then gives it its price. The report names the products that were taken
at no price, since they make a month look cheaper than it was.

## The last price

A product at a point has many batches and, wherever one price has to be said, one price: **the last one it came
in at** — of a supply, an order to stock, an accepted shipment or a count. Decided 2026-12-27. It is the price of the
batch that goods entered last, a corrected price included, and it stays when nothing is left: that batch is never removed. What was cancelled — a
supply or an order to stock — is no longer an arrival, and the one before it decides.

It is the price in the list of balances, what a thing [costs a point](../catalog/pricing.md#what-an-ingredient-costs-in-a-calculation),
the ingredients of a material cost, and what a count's surplus comes in at. **Sums never use it**: a sum at cost is
taken by batches, so quantity times the last price may differ from it.

## Changing a batch's price

A price entered wrongly cannot be repaired by counting: a [count](inventory.md) values
what it finds at the [last price](#the-last-price), which is the wrong one. So a batch's price can be changed
directly.

- The same price returns the batch untouched
- **A batch already exists at the new price** → its quantity absorbs this one's and this row is
  removed. Two batches at one price never coexist
- Otherwise the price is corrected in place
- **What was already taken from the batch keeps the old price**: movements are not rewritten

It needs `prices.edit`. It repairs a mispriced [supply](../supply/supply.md#a-mistake-in-a-supply) once the
product was counted; before that the supply is cancelled and entered again.

## What batches by price do not give

Traceability. Two deliveries at the same price are one row, so the system cannot answer which
delivery a bag came from, when it was roasted or when it expires. The decision is deliberate — the
batch exists to carry a price, not a lot.
