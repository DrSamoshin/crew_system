---
title: Balances and Batches
type: page
tags: [crew_system, operations, stock, batches, fifo, negative]
sources: []
related: [_index.md, movements.md, inventory.md, ../catalog/product.md, ../catalog/units.md, ../economics/month-close.md, ../supply/supply.md, ../access/rights-and-roles.md, ../selling/refunds.md, ../catalog/products.md, ../supply/_index.md, stock-balances.md]
updated: 2026-09-19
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

## Deduction walks batches, oldest first

1. Load the point's batches for the product, oldest first
2. Each batch contributes what it can; one consumed exactly or beyond contributes everything and its
   row is removed
3. **The last batch takes whatever remains and is allowed to go negative**
4. What comes back is a list of quantity and price actually taken — the basis of every cost figure

The last-batch rule is why a stale count never blocks a sale, and why a negative balance is a normal
state to find rather than a corruption.

## A negative balance is allowed, and is somebody's job to clear

A member of staff sells a cappuccino whose milk has not been entered yet. The sale goes through and
the balance goes below zero. Refusing the sale is not an option — a till cannot turn a guest away
over paperwork.

Clearing it is a supply or an [inventory count](inventory.md), and **a negative balance blocks the
month close**: a business that does not enter its deliveries at the prices it paid has no economics
worth reporting. See [month-close](../economics/month-close.md).

**A supply into a negative batch overwrites its price.** The negative is a debt and the supply is
what pays it, priced at what was actually paid, whatever the old figure was.

## Cost is zero only before the first supply

If a product at a point has **never** had a batch, a deduction takes nothing and costs nothing.

That is a condition of the first days and not a standing defect: once one batch exists, the last one
absorbs every further deduction and keeps its price, so everything afterwards is costed at the last
known price.

## Changing a batch's price

A price entered wrongly cannot be repaired by counting: an [inventory count](inventory.md) values
what it finds at the last known price, which is the wrong one. So a batch's price can be changed
directly.

- The same price returns the batch untouched
- **A batch already exists at the new price** → its quantity absorbs this one's and this row is
  removed. Two batches at one price never coexist
- Otherwise the price is corrected in place

It is a right of its own, of the same class as applying an inventory difference: it moves money and
no counterparty confirms it. It is also the only way to repair a mispriced
[supply](../supply/supply.md), which cannot itself be edited.

## What batches by price do not give

Traceability. Two deliveries at the same price are one row, so the system cannot answer which
delivery a bag came from, when it was roasted or when it expires. The decision is deliberate — the
batch exists to carry a price, not a lot.
