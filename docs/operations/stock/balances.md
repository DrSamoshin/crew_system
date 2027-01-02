---
title: Balances and Batches
type: page
tags: [crew_system, operations, stock, batches, fifo, negative]
sources: []
related: [_index.md, movements.md, inventory.md, ../catalog/product.md, ../catalog/units.md, ../economics/month-close.md, ../supply/supply.md, ../access/rights-and-roles.md, ../selling/refunds.md, ../catalog/products.md, ../supply/_index.md, stock-balances.md, ../selling/order.md, ../transfers/shipment-and-receipt.md, ../transfers/requests.md, ../../web/stock.md, conversion.md, ../supply/restocking.md, ../economics/point-economics.md]
updated: 2027-01-02
stable: false
---

# Balances and Batches

## A batch

Stock is kept **per point, per product, per price**. That is a batch, and the price being
part of its identity is what lets a deduction be costed rather than only counted. A price is more than one
figure: the VAT in it, the internal price and what the goods really cost belong to it — the whole key is in
[stock_balances](stock-balances.md).

Quantity is in the product's base unit — see [units](../catalog/units.md).

- Supplying at a price that already has a batch, with the same VAT in it, **tops that batch up**
- Supplying at a new price, or at the same one with another rate of [VAT](../economics/point-economics.md#vat), **creates a batch**
- Two batches of one product at one point are never alike in all of this; those that are merge
- **What was made at the point carries a second figure, its internal price** — see
  [pricing](../catalog/pricing.md#the-internal-price-travels-with-the-goods). It is part of the batch's
  identity too
- **Goods from an own point, and what is made or converted of them, also carry what they
  [really cost](../economics/point-economics.md#two-blocks-with-the-same-lines)**, with the VAT in it. Two batches that differ only by that stay apart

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
| **Reserved** | What open [orders](../selling/order.md#an-open-order) will take when completed: ready goods as far as there are any, and by recipe the ingredients of the rest |
| **Available** | On hand less reserved |

- **A reserve appears when the order is opened** and ends when it is completed, which takes the goods out of stock, or
  cancelled. A shipment reserves nothing: its goods have already left. Decided 2026-12-28
- **The ingredients of the rest are reserved for an order for another point**, as it takes them. A guest's order reserves the product itself when it is kept in stock, all of it: of 3 croissants
  with 1 on the shelf 3 are reserved, and available is −2. Decided 2027-01-01
- **What an earlier line of the same order makes** is not reserved for a later one: dough made for its croissants
- **It is a quantity only.** What the goods cost is known when they leave, by batches
- **Ready goods are reserved only while available**, the order opened earlier first, so two orders are never promised one cake. **Ingredients
  may be reserved above what is on hand**: available is then below zero and says what to buy
- **The reserve is calculated from the open orders** and has no table of its own: a second record of the same
  quantity could disagree with the first. The stock screen shows it, and which orders hold it

A product with [limits](../supply/restocking.md#limits) is low when what is available is below its minimum.

## A shortage warns and never blocks making or selling

A barista sells a cappuccino whose milk has not been entered yet. The sale goes through and the
balance goes below zero: a till cannot turn a guest away over paperwork. The same holds for
the ingredients of any order. Whoever completes it sees what is short, or taken from a reserve, and completes it all
the same. So do goods handed over to a guest or [sent to another point](../selling/order.md#completing-an-order). Only what is
[converted](conversion.md#no-more-than-is-available) has to be there. Decided 2026-12-27, for goods sent to a point 2027-01-02.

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
in at** — of a supply, an order to stock, a [conversion](conversion.md), an accepted shipment or a count. Decided 2026-12-27. It is the price of the
batch that goods entered last, a corrected price included, and it stays when nothing is left: that batch is never removed. What was cancelled — a
supply, an order to stock or a conversion — is no longer an arrival, and the one before it decides.

It is the price in the list of balances, what a thing [costs a point](../catalog/pricing.md#what-an-ingredient-costs-in-a-calculation),
the ingredients of a material cost, and what a count's surplus comes in at. **Sums never use it**: a sum at cost is
taken by batches, so quantity times the last price may differ from it.

## Changing a batch's price

A price entered wrongly cannot be repaired by counting: a [count](inventory.md) values
what it finds at the [last price](#the-last-price), which is the wrong one. So a batch's price can be changed
directly.

- The same price returns the batch untouched
- **A batch [alike in everything](#a-batch) already exists at the new price** → its quantity absorbs this one's and this row is
  removed
- Otherwise the price is corrected in place
- **What was already taken from the batch keeps the old price**: movements are not rewritten

It needs `prices.edit`. It repairs a mispriced [supply](../supply/supply.md#a-mistake-in-a-supply) once the
product was counted; before that the supply is cancelled and entered again.

## What batches by price do not give

Traceability. Two deliveries at the same price and rate of VAT are one row, so the system cannot answer which
delivery a bag came from, when it was roasted or when it expires. The decision is deliberate — the
batch exists to carry a price, not a lot.
