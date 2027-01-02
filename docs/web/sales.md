---
title: Sales
type: page
tags: [crew_system, web, ui, sales, orders, refunds, discounts]
sources: []
related: [_index.md, stock.md, catalogue.md, organisation.md, costs.md, design.md, languages.md, ../operations/selling/order.md, ../operations/selling/tags.md, ../operations/selling/refunds.md, ../operations/selling/statuses.md, ../operations/discounts/directory.md, ../operations/catalog/consumables.md, ../operations/access/rights-and-roles.md, ../operations/transfers/requests.md, ../operations/points/capabilities.md, ../first-feature.md, design/screens/sales/_index.md, ../operations/transfers/shipment-and-receipt.md, ../operations/selling/order-transactions.md]
updated: 2027-01-02
stable: false
---

# Sales

A section of its own: **everything a chosen point does for somebody else**, a guest or another point, from the request to the hand-over. What an
order is and how it is paid is in [order](../operations/selling/order.md). Discussed with the owner 2026-12-30.

**The way is one, whoever asked**: whoever makes coffee or bakes does the same for a guest and for a neighbour. The tabs stand in its order, and an
order is in one of them at a time. Decided 2027-01-01, was: the orders for other points, their requests and their shipments in [Stock](stock.md),
and New order a tab.

| Tab | What stands there | What is done |
|---|---|---|
| **Requests** | What guests and other points ask this point for | Accept, Decline |
| **In progress** | Orders being made | Complete |
| **Shipments** | Completed orders that wait to leave or are on the way | Send; Delivered or Not accepted for a guest |
| **Completed** | What was handed over, delivered or received | Look, refund, ship again |

- **On site and to go** pass Shipments by. An order for another point comes to Completed when that point has received it
- **Each of the first three says how many** there are: new requests, orders, shipments not ended. The section opens on In progress
- **Requests and Shipments are shown** at a point with the order type [Shipment](../operations/points/capabilities.md) on, or while anything is left there
- **New order** is a button and not a tab: at the top right of every tab, on a phone pinned to the bottom, with `sales.edit`
- **Requests are not written here**: a point asks in [Stock](stock.md#requests), and a guest will ask by themselves. An order needs no request. What a point makes for its
  own stock is there too

Shown with `sales.view` at any point, changed with `sales.edit`, one right for the whole section — see
[rights-and-roles](../operations/access/rights-and-roles.md#stock-and-the-catalogue). The point is chosen at the top as in [stock](stock.md), of
those with On site, Takeaway or Shipment on.
**No explanations stand on these screens**: what a rule means is here and not in the interface.
**Times and days are on the point's clock**, not the device's. Decided 2026-12-31.

## New order

**A window over the tab it was opened from**, almost as large as the screen, 24 px from every edge; on a phone a full page. Its title names the point.
`/orgs/{org_id}/points/{point_id}/sales/new` opens it over In progress.

- **It closes when the order is written**, and the next one begins with the button again. A message names the number: "Order 15 is paid". When the
  order is refused, the window stays with everything in it and says why. Decided 2027-01-01, was: a form that emptied for the next guest
- **Closed with products in it**, by the cross or Esc, it asks whether to drop the order; empty, it closes at once. A press beside the window does nothing
- **What is sold**: the products with an external price at the point, as tiles with the name and the price; a search by name and the
  categories in a row above. A tap adds one, the next tap one more. A tile says nothing about a missing recipe or stock
- **The order** stands at the right; on a phone a bar at the bottom shows how many and the sum, and opens it as a page
- **The type** at its top: On site, Takeaway, Delivery, For a point, of those the point works with; the first is chosen
- **A line**: the name, the quantity with minus and plus, the sum. A product sold by weight or volume asks its quantity. Minus at
  one takes the line away. A line by weight or volume has one typed quantity: minus takes the line away, plus or a press on the
  quantity asks it again. Decided 2026-12-31
- **A discount** of a line opens the [list](../operations/discounts/directory.md); **Discount on the order** gives one to every line. A line
  with one shows its name, the old sum struck through and the new one
- **Tags** — any number from the [list](../operations/selling/tags.md) — and a comment
- **Payment**: Cash, Card or Transfer; nothing is chosen beforehand, and the two buttons wait for it
- **Take payment** writes the order and it is in progress; **Paid and completed** does both, for what needs no making: a bottle of water, a cake from the display
- **The two buttons stand one under the other**, over the whole width of the order, the main one above, on a desktop too; so do Open the order and Open and complete. Side by side the Russian
  words did not fit in a line. Decided 2027-01-01
- **Delivery** adds a name, a telephone, an address, the day and the delivery price. It has no Paid and completed: its shipment is made when the order is completed
- **For a point** is an order for another point without a request. It asks which point and for which day; the tiles are what is kept in
  stock, with how much is available in place of the price. It has no discounts, tags and payment: between own points
  [nobody pays](../operations/selling/order.md#between-points-nobody-pays). Two buttons: Open the order, and Open and complete. Changing the type to it or from it
  keeps the products that are offered there too and names those that are not

## Requests

`/orgs/{org_id}/points/{point_id}/sales/requests`

- **Guests cannot ask yet**: until [their own way of asking](../operations/transfers/requests.md#a-guests-request) is built, all requests here are of points, and what these pages say of a
  guest's request is built with it
- **A row**: from whom — a guest or a point — for which day, what, a comment, and for a guest whether it is paid. The nearest day first
- **It is not changed and not cancelled here**: whoever wrote it does that [where it was written](stock.md#requests), until it is accepted or declined
- **Accept** opens the window [New order](#new-order) filled in from the request — see [an order by a request](#an-order-by-a-request). Nothing is written by the press itself
- **Decline** asks for a reason, which may be left empty. A paid one has no Decline
- **New / Accepted and declined** switches the list. An accepted one says how far its order has got and opens it; where the order differs, both are seen: what was asked and what
  is in the order, and later what came. One whose order was cancelled stands among the new again, with Accept and Decline

### An order by a request

The window New order, titled "Order by the request of" and the name. For whom and the type are fixed by the request; the day, the address, the delivery price and the comment come from it and may
be corrected. Decided 2027-01-01, was: Accept wrote the order at once and it was changed afterwards.

- **The products are those of the request, and may be changed before the order is written**: another quantity, one taken away, one added, one in place of
  another. Each line that was asked says how much: "asked 30". A line that was asked and taken away stays at the end, struck through, with Put back; an added one says Added
- **The order is written by the button of the window**: Open the order for a point, Take payment for a guest, for the sum of what is in the order. Only then is the request
  accepted and the order In progress, and a message names the number
- **Closed without it, nothing has happened**: the request is still new, with Accept and Decline, and nothing of the window is kept. It asks before closing when something was changed
- **The price** of a product that was asked for is that of the request, whatever quantity of it is taken; one that was not asked has the price of today. Discounts and tags are given as in
  any order
- **A request a guest has paid becomes an order as it is**: no product, quantity or price is changed. Accept opens a dialog with for whom, the address, the day, the products and how it was
  paid; the address, the day and the comment may be corrected. **Open the order** writes it, Cancel leaves the request new. What the guest wants besides is an order of its own
- **On a phone** the window opens on the order, and Add a product leads to the tiles
- **When the other side has changed or cancelled the request meanwhile**, the order is not written: the window says so and shows the request as it is now

## In progress

`/orgs/{org_id}/points/{point_id}/sales`

- **Ordered**, above the cards while anything is ordered for a day: for a chosen day each product, how much and for whom — "Order 17, Pilies 4: 20". An order named there opens. It does not say what
  to make and what is in stock: the cook decides. See [what is ordered from a point](../operations/transfers/requests.md#what-is-ordered-from-a-point)
- **Cards, those of a guest and of a point together**: the number, since when, the type — for a point its name — what is in it with quantities, the tags
  and the comment. What has a day shows it. First those without a day and those for today or before, the oldest first; then the later days. A card of an
  earlier day says its date
- **Complete** on the card, at once and with no question. A delivery and an order for a point then stand in [Shipments](#shipments). For a point a product without a recipe
  that is not all there is named over the button in red, "Missing: peanut paste"; it is a warning, and the button [works all the same](../operations/selling/order.md#completing-an-order). Decided 2027-01-02, was: disabled
- **The type** is changed on the card between On site and Takeaway; tags and the comment by opening the order
- **A card for a point opens [the order](#an-order-for-a-point)**, which may still be changed

## An order for a point

`/orgs/{org_id}/points/{point_id}/sales/orders/{order_id}`, a page of its own while it is open

- **For whom and for which day** at the top, both changed while it is open. Each line: what was asked when it came from a request, and the quantity; a product is added and taken away
- **Nothing says what is taken from stock and what is made.** Only a product without a recipe that is not all there says so, in red: "4 missing, to buy"
- **With `prices.view`, what it brings**: the sum at internal prices. What it cost is seen once it is completed
- **Complete the order** asks nothing more, and works while something is missing too. **Cancel the order** is confirmed; its request then stands among the new again

## Shipments

`/orgs/{org_id}/points/{point_id}/sales/shipments`

What leaves this point. What comes to it is received in [Stock](stock.md#shipments).

- **A row**: to whom, by which order, for which day, what, the status, since when, the next step — **Send** for a ready one; on the way, **Delivered** and **Not
  accepted** for a guest's, the second confirmed. What goes to a point waits there until that point receives it
- **One on the way for more than a day is first**, with a banner; then those ready, by the day they are needed
- **None is made here**: a shipment appears when an order is completed
- **A row opens the shipment** in a drawer: its lines, never changed, a link to the order, Cancel, confirmed. A guest's name, telephone, address and comment are
  corrected there until it leaves
- **Cancel** is there while it is not received. The confirmation says that the order stays completed, and can be shipped again or refunded
- **Ended, it leaves the tab**: the order stands in Completed with Delivered, Received, Not accepted or Shipment cancelled

## Completed

`/orgs/{org_id}/points/{point_id}/sales/completed`

- **A day**, today by default, chosen from the [calendar](design.md#choosing-a-period); a search by number; filters by type, payment and
  tag. An order stands on the day it was completed, whenever its shipment ended
- **What the day brought**, above the list for what is shown: the sum less refunds, how many orders, and cash, card and transfer apart.
  Money stands on the day and under the method it was paid, and a refund on the day and under the method it was given back, so an order still in progress or on the way is in the sums of its
  day. **Orders for points are in none of these figures**
- **A row**: the number, the time, what, the type, the tags, how it was paid, the sum, and Refunded or Partly refunded. One for a point says For and its name, and has a
  dash for the payment and the sum. One cancelled while it was open stands there as Cancelled, on the day it was cancelled

## An order

Opens from a row or a card: a drawer on a desktop, a page on a phone. The number, the day and time, the type, who took it; the
lines with their discounts; the total and how and when it was paid; tags and the comment, changed there; its refunds with who, when and the
reason; for one that was shipped, its shipment with the status. **Refund** while something is left to give back — only for a completed one, and for a delivery once its shipment has ended.
**Ship again**, with `sales.edit`, for an order whose shipment was cancelled or not accepted while something is not refunded; it then stands in
Shipments again.

A completed one for a point has for whom, its request, what was sent and what came, and with `prices.view` the material cost and the sum at internal
prices; the refunds the system wrote for a shortage are listed.

## Refund

For each line how many of what is not refunded yet, and for what is kept in stock Lost or Back in stock; for a delivery its price,
whole; **how the money was given back** — Cash, Card or Transfer, the method it was paid by chosen beforehand; **a reason, optional**. The button says the sum. See [refunds](../operations/selling/refunds.md).

## Mock-ups

How they look — read with [design](design.md). Behaviour stays as described above.

- [sales accept a paid request desktop](design/screens/sales/sales-accept-a-paid-request-desktop.png)
- [sales accept a paid request phone](design/screens/sales/sales-accept-a-paid-request-phone.png)
- [sales an order by a request desktop](design/screens/sales/sales-an-order-by-a-request-desktop.png)
- [sales an order by a request phone](design/screens/sales/sales-an-order-by-a-request-phone.png)
- [sales an order desktop](design/screens/sales/sales-an-order-desktop.png)
- [sales an order for a point desktop](design/screens/sales/sales-an-order-for-a-point-desktop.png)
- [sales an order for a point phone](design/screens/sales/sales-an-order-for-a-point-phone.png)
- [sales an order phone](design/screens/sales/sales-an-order-phone.png)
- [sales choose a discount desktop](design/screens/sales/sales-choose-a-discount-desktop.png)
- [sales choose a discount phone](design/screens/sales/sales-choose-a-discount-phone.png)
- [sales completed desktop](design/screens/sales/sales-completed-desktop.png)
- [sales completed phone](design/screens/sales/sales-completed-phone.png)
- [sales in progress desktop](design/screens/sales/sales-in-progress-desktop.png)
- [sales in progress phone](design/screens/sales/sales-in-progress-phone.png)
- [sales new order delivery desktop](design/screens/sales/sales-new-order-delivery-desktop.png)
- [sales new order delivery phone](design/screens/sales/sales-new-order-delivery-phone.png)
- [sales new order desktop](design/screens/sales/sales-new-order-desktop.png)
- [sales new order for a point desktop](design/screens/sales/sales-new-order-for-a-point-desktop.png)
- [sales new order for a point phone](design/screens/sales/sales-new-order-for-a-point-phone.png)
- [sales new order phone](design/screens/sales/sales-new-order-phone.png)
- [sales refund desktop](design/screens/sales/sales-refund-desktop.png)
- [sales refund phone](design/screens/sales/sales-refund-phone.png)
- [sales requests desktop](design/screens/sales/sales-requests-desktop.png)
- [sales requests phone](design/screens/sales/sales-requests-phone.png)
- [sales shipments desktop](design/screens/sales/sales-shipments-desktop.png)
- [sales shipments phone](design/screens/sales/sales-shipments-phone.png)
- [sales the order before payment phone](design/screens/sales/sales-the-order-before-payment-phone.png)
