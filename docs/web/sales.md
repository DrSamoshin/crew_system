---
title: Sales
type: page
tags: [crew_system, web, ui, sales, orders, refunds, discounts]
sources: []
related: [_index.md, stock.md, catalogue.md, organisation.md, costs.md, design.md, languages.md, ../operations/selling/order.md, ../operations/selling/tags.md, ../operations/selling/refunds.md, ../operations/selling/statuses.md, ../operations/discounts/directory.md, ../operations/catalog/consumables.md, ../operations/access/rights-and-roles.md, ../operations/transfers/requests.md, ../operations/points/capabilities.md, ../first-feature.md, design/screens/sales/_index.md]
updated: 2026-12-31
stable: false
---

# Sales

A section of its own: the orders of guests at a chosen point. What an order is and how it is paid is in
[order](../operations/selling/order.md#a-guests-order). Discussed with the owner 2026-12-30.

Shown with `sales.view` at any point, changed with `sales.edit` — see
[rights-and-roles](../operations/access/rights-and-roles.md#stock-and-the-catalogue). Tabs: **New order**, **In progress** with how many
there are, **Completed**. The point is chosen at the top as in [stock](stock.md), of those with On site, Takeaway or Shipment on.
**No explanations stand on these screens**: what a rule means is here and not in the interface.
**Times and days are on the point's clock**, not the device's. Decided 2026-12-31.

## New order

`/orgs/{org_id}/points/{point_id}/sales/new`, with `sales.edit`

- **What is sold**: the products with an external price at the point, as tiles with the name and the price; a search by name and the
  categories in a row above. A tap adds one, the next tap one more. A tile says nothing about a missing recipe or stock
- **The order** stands at the right; on a phone a bar at the bottom shows how many and the sum, and opens it as a page
- **The type** at its top: On site, Takeaway, Delivery, of those the point works with; the first is chosen
- **A line**: the name, the quantity with minus and plus, the sum. A product sold by weight or volume asks its quantity. Minus at
  one takes the line away. A line by weight or volume has one typed quantity: minus takes the line away, plus or a press on the
  quantity asks it again. Decided 2026-12-31
- **A discount** of a line opens the [list](../operations/discounts/directory.md); **Discount on the order** gives one to every line. A line
  with one shows its name, the old sum struck through and the new one
- **Tags** — any number from the [list](../operations/selling/tags.md) — and a comment
- **Payment**: Cash, Card or Transfer; nothing is chosen beforehand, and the two buttons wait for it
- **Take payment** writes the order and it is in progress; **Paid and completed** does both. The form empties for the next guest, and a
  message names the number of the order: "Order 15 is paid"
- **Delivery** adds a name, a telephone, an address, the day and the delivery price. It has no Paid and completed: its shipment is made when the order is completed

## In progress

`/orgs/{org_id}/points/{point_id}/sales`

- **Cards, the oldest first**: the number, since when, the type, what to make with quantities, the tags and the comment. A card of an
  earlier day comes before all and says its date
- **Complete** on the card, at once and with no question. For a delivery its shipment appears in
  [Shipments](stock.md#shipments)
- **The type** is changed on the card between On site and Takeaway; tags and the comment by opening the order

## Completed

`/orgs/{org_id}/points/{point_id}/sales/completed`

- **A day**, today by default, chosen from the [calendar](design.md#choosing-a-period); a search by number; filters by type, payment and
  tag
- **What the day brought**, above the list for what is shown: the sum less refunds, how many orders, and cash, card and transfer apart.
  Money stands on the day it was paid and refunds on the day they were made, so an order still in progress is in the sums of its
  day
- **A row**: the number, the time, what, the type, the tags, how it was paid, the sum, and Refunded or Partly refunded

## An order

Opens from a row or a card: a drawer on a desktop, a page on a phone. The number, the day and time, the type, who took it; the
lines with their discounts; the total and the payment; tags and the comment, changed there; its refunds with who, when and the
reason. **Refund** while something is left to give back — only for a completed one, and for a delivery once its shipment has ended.
**Ship again**, with `sales.edit`, for a delivery whose shipment was cancelled or not accepted while something is not refunded; it
stands here and not in Stock.

## Refund

For each line how many of what is not refunded yet, and for what is kept in stock Lost or Back in stock; for a delivery its price,
whole; **a reason, optional**. The button says the sum. See [refunds](../operations/selling/refunds.md).

## Mock-ups

How they look — read with [design](design.md). Behaviour stays as described above.

- [sales an order desktop](design/screens/sales/sales-an-order-desktop.png)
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
- [sales new order phone](design/screens/sales/sales-new-order-phone.png)
- [sales refund desktop](design/screens/sales/sales-refund-desktop.png)
- [sales refund phone](design/screens/sales/sales-refund-phone.png)
- [sales the order before payment phone](design/screens/sales/sales-the-order-before-payment-phone.png)
