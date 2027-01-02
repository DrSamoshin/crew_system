---
title: Restocking
type: page
tags: [crew_system, operations, supply, limits, restocking, purchasing]
sources: []
related: [_index.md, supply.md, restocks.md, ../stock/_index.md, ../stock/balances.md, ../stock/conversion.md, ../stock/stock-movements.md, ../transfers/requests.md, ../selling/refunds.md, ../access/rights-and-roles.md, ../points/capabilities.md, ../_todo.md, ../../web/stock.md]
updated: 2027-01-02
stable: false
---

# Restocking

How a point gets what is running out: a limit says that little is left, the point asks, and one person decides for all points
where each thing comes from. Discussed and decided 2026-12-29.

```
low at a point ──► restock request ──► each line decided:
                                         from a point ─► an ordinary request to it
                                         ordered ──────► bought outside; Receive enters the supply
                                         declined
```

**The system shows what is short, a person decides where it comes from.** It does not know that milk is bought and croissants are
baked in the workshop, and nobody has to tell it in advance.

## Limits

**Two figures for an ingredient at a point**, both in its unit:

| Figure | Milk | Meaning |
|---|---|---|
| **Minimum** | 10 l | Less than this is low |
| **Up to** | 40 l | How much there should be after restocking |

- **Each point has its own**: one sells more milk than another
- **Both or neither**, and the minimum is below the other. Without limits a product is never low, but can be asked for by hand
- Set by whoever holds `purchasing.edit` at the point, seen with `stock.view`: a barista does not move them
- **Set in three places, the same figures**: for all products of a point in the tab [Limits](../../web/stock.md#limits), for one
  product at every point on [its card](../../web/catalogue.md#a-card), and on the product's page at the point. Decided 2026-12-31

## Low

A product is **low when what is [available](../stock/balances.md#on-hand-reserved-available) is below its minimum**. What is reserved
for open orders is not counted as left.

**What is coming** is said beside it: asked and not decided, asked from a point, ordered. **It is offered for a restock
request when what is available and what is coming together are below the minimum**, so nothing is asked for twice. The quantity offered is what is missing up to
the upper figure:

```
offered = up to − available − coming          whole pieces, rounded up, for a card in pieces
```

8 l available and nothing coming: 32 l. Both are calculated when read and stored nowhere.

**What has no limits is never offered.** That is how a product nobody buys is kept out: coffee for drinks is
[converted](../stock/conversion.md) from packs, so limits are set on the packs and not on it. Nothing marks such a
product but the limits not set on its card. The price of it: it is never shown as low either. Decided 2026-12-30.

## A restock request

The point says what it needs and not from whom. That is how it differs from a [request](../transfers/requests.md), which asks one
point.

- **Lines**: an ingredient and a quantity, filled in with what is low. Each can be changed or removed, and any other ingredient added. A
  comment for all of it: one given while a request is open replaces its comment
- **One is open at a point at a time.** Until a line of it is decided, new lines are added to it, and a product already in it has its quantity
  changed. After that a new one begins. A product still waiting in an earlier one is not added again: its quantity is changed there
- **A line is withdrawn** by the point while it waits
- It moves nothing and reserves nothing

## Deciding

Whoever holds `purchasing.edit` sees the waiting lines of all their points together, the same product of several points under one name,
with what is available at the points that could give it. **Each line is decided by itself**, and several at once when the
decision is the same. The quantity can be corrected; what was asked stays seen.

| Decision | What happens |
|---|---|
| **From a point** | Which one, of those with [Shipment](../points/capabilities.md) among their order types, and for which day. The lines of one asking point become one new [request](../transfers/requests.md) to it |
| **Ordered** | It is bought outside and on its way. How it was ordered and from whom is not recorded |
| **Declined** | It will not come, with a reason when there is one |

- **One line, one decision.** A part from a neighbour and the rest bought is not split: what is still short is offered again
- **A request made so is not changed by the asking point, only cancelled** while it is new. Declined or cancelled, it gives its lines back
  to waiting, with the reason. When the point has meanwhile asked for the same product again, both lines wait and each is
  decided by itself; asking once more changes the later one. Decided 2026-12-30. **The same when the goods never came**: its order was completed, the shipment cancelled,
  and the order then [refunded whole](../selling/refunds.md#an-order-with-a-shipment). The goods are still needed, so the lines wait for another decision, and the point may withdraw them. While
  such an order is not refunded whole it may be shipped again, and the lines stay with it. Decided 2027-01-02. Otherwise the line shows how far the request has got, and is received with its shipment
- **Ordered is taken back** while nothing came by it: the line waits again
- **A declined line** is closed. What is still low is offered again

## Receiving what was ordered

**Receive** stands at an ordered line, at the point, for `stock.edit`. It opens a [supply](supply.md) with the product and the quantity
filled in; the price comes from the invoice. Saving enters the supply and closes the line.

- **Less came**: the quantity is corrected, and it is asked whether the rest is still coming. If it is, the line stays ordered for
  the rest and is received again; if not, it is closed
- **More came**: it is entered as it is, and the line is closed
- **A supply entered so and [cancelled](supply.md#a-mistake-in-a-supply)** makes the line ordered again
- A supply without a line is entered as before: nobody has to ask before buying

## Rights

**`purchasing` is a feature of a point.** One person buys for all points here, so it stands in an organisation role and reaches every
point; for one point it is given in a role there. `view` sees the lines and decisions, `edit` decides them and sets
limits. Asking, withdrawing and receiving are `stock.edit`. No price is shown in it. See
[rights-and-roles](../access/rights-and-roles.md#stock-and-the-catalogue).

## Not in it yet

Suppliers, what they sell in — a box of 12 l —, the text of an order, prices and their comparison, a day something is expected.
The owner decided to mark as ordered first and to build the rest over it — see [_todo.md](../_todo.md).
