---
title: Stock
type: page
tags: [crew_system, web, ui, stock, supply, requests, orders, shipments, delivery]
sources: []
related: [_index.md, catalogue.md, costs.md, design.md, languages.md, ../operations/stock/_index.md, ../operations/stock/balances.md, ../operations/stock/inventory.md, ../operations/supply/supply.md, ../operations/selling/order.md, ../operations/transfers/_index.md, ../operations/transfers/requests.md, ../operations/transfers/shipment-and-receipt.md, ../operations/access/rights-and-roles.md, design/screens/stock/_index.md, ../first-feature.md]
updated: 2026-12-27
stable: false
---

# Stock

A section of its own with five tabs — **Balances, Requests, Orders, Shipments, Counts** — for the point chosen at
the top; whoever has one point sees it at once. What happens to goods is in
[stock](../operations/stock/_index.md). Drawn and gone through with the owner 2026-12-27.

The section is shown with `stock` or `inventory` at any point; the first four tabs with `stock`, Counts with
`inventory`. **Costs and sums appear only with `prices.view`** at the point; without it the columns are absent.
See [rights-and-roles](../operations/access/rights-and-roles.md#stock-and-the-catalogue).

## Balances

`/orgs/{org_id}/points/{point_id}/stock`

- **A row**: the product with its category, on hand, reserved, available, the [last price](../operations/stock/balances.md#the-last-price) of a
  kilogram, litre or piece and the sum at cost, which is by batches. Above the list, the sum of the whole stock at cost
- **Search by name and a category**, over the loaded list; a phone has the search only
- **What is below zero stands first**, and a banner names it
- **A row opens the product at this point** (`.../stock/{product_id}`): its batches with their prices, which orders and shipments reserve it, its
  movements. "Reserved by" stands first, with to whom, the status, since when and the quantity; a row opens the shipment, and
  the section is absent when nothing is reserved. A batch's price is changed there with `prices.edit`, and a supply is cancelled there, confirmed, while
  the product was not counted since. A batch says since when it is there; each movement says what was on hand after it, counted
  back from today's balance in the order movements were entered
- **Add a supply**: what came, how much and in which unit, the price for all of it or per unit, the date — today by
  default. It shows what is there now, the price per unit it comes to and the last one. "Add and enter another"
  keeps the form open for the next line of a delivery

## Requests

`/orgs/{org_id}/points/{point_id}/requests`

- **To make**, above the list at a point that works to stock: for a chosen day each product, how much was ordered, from which
  orders, how much of it is from stock and what is left to make. A row opens the orders it comes from
- **The list**: from whom or to whom, for which day, what, the status and the next step — Accept and Decline, Open the
  order once accepted, Record payment for a guest. A point that does not work to stock has Make a shipment there. Open ones first; done, declined, cancelled and not accepted behind a switch. A done one shows what was asked
  and, on a line where it differs, what came: "30, 25 came". A declined one shows its reason. None of them has a step
- **One's own new request** has Change and Cancel, a guest's only until it is paid; an accepted one with no shipment has Decline beside its step. A
  request with a shipment shows the status of that shipment and no step
- **New request**: who asks — this point or a guest — which point is asked, for which day, products with what is left
  here, a comment. For a guest also the fields of a [delivery](#delivery-to-a-guest)

## Orders

`/orgs/{org_id}/points/{point_id}/orders`

Shown at a point with the order type "to stock". The list: number, day, who opened it, what, planned and made, status, with a filter All, Open,
Completed, Cancelled. An order of several products has them one under another in its row. With `prices.view` a completed
one shows its material cost, the amount its products came in at.

- **An order**: products with the planned and the made quantity, and what leaves stock for the made one, with what
  is on hand and what stays. What is short is first, in red, with a warning; Complete stays enabled
- **Costs on an order**, with `prices.view`: of each ingredient, of one piece and in total. An open order shows an estimate at the
  prices of its ingredients, a completed one what its products came in at
- **An order for a request** says for whom and for which day. Each line has what was asked, the quantity in the order, how much is
  from stock and what is left to make; the quantity and the part from stock are changed until it is completed, a guest's are
  not. Complete the order makes the shipment, and says so; it is disabled, with the reason, while a line that cannot be made
  is not all in stock, or a guest's is not whole. The list shows for whom it is, and a filter For requests, To stock
- **A new order** has the same layout: the day, products with planned and made quantities, and two buttons, Open the order and
  Complete the order. It has no mock-up of its own
- **Complete the order** asks nothing more: the figures are already seen
- **Cancel** is on an open order, and on a completed one while it is still
  [possible](../operations/selling/order.md#cancelling-a-completed-order-to-stock); the refusal names what is in the way

## Shipments

`/orgs/{org_id}/points/{point_id}/shipments`

- **The list, in and out**: from whom or to whom, by a request or not, what, the status, since when, the next step —
  Send for a ready one, Receive for one coming here, Delivered and Not accepted for a guest's, the second confirmed. One on the way for more than a day is
  first, with a banner. Filters: Open, Received, Cancelled — with those not accepted — and In and out, In, Out. A shipment by a request says the day it is
  needed
- **A row opens the shipment** in a drawer, built from the existing pattern: its lines, changed while it is ready unless they come from an order — of a paid delivery only the name,
  the telephone, the address and the comment — Cancel, confirmed,
  and Record payment on an unpaid delivery, which stands in place of Send until it is paid
- **A received one** shows what came, with what was sent beside a line where it is less; Since is then the day it was received
  or cancelled. In its drawer each line has both quantities and, with `prices.view` at the point looking, the sum the receipt
  settled, per line and in total: the same figure at both points. The sender's profit is only in the month report
- **New shipment**: to which point, products and quantities, never above what is available
- **Receive**: what was sent and what came, filled with what was sent. Less than sent is a warning that the rest
  stays with the sender. With `prices.view` each line and the total say what the point pays, for what it receives
- **Cancel** is on a shipment of one's own, while it is not received

### Delivery to a guest

Name, telephone, address, a comment; products from this point's stock at its external prices; the delivery price; the sum
to pay and how it was paid. With "Not yet" it is created and cannot be sent — see
[delivery](../operations/transfers/shipment-and-receipt.md#delivery-to-a-guest).

## Counts

`/orgs/{org_id}/points/{point_id}/counts`

The list: day, the whole stock or a category, who, how many products were counted, the sum of the difference or
"Opening stock" of an applied one, open or applied. An open one shows no sum in the list: half a count says nothing. A count says when the point was last counted. **"Of how many" is shown only
while a count is open**, "9 of 10": an applied one says how many were counted and nothing else, since the catalogue has
changed since. Decided 2026-12-27.

- **New count**: the whole stock or a category, and the day — today or an earlier one. Whoever counts is offered the
  categories without the right to the catalogue
- **A count**: each product with a field for what was found. What should be there, the difference and its cost
  appear only once a quantity is entered. An empty field is "Not counted" and is left as it is. What is on the way from the point is named under the
  product, "100 pcs on the way, not to be counted", also before a quantity is entered; what should be there is already without it. It saves itself
- **Apply the count** confirms with how many products were not counted and, with `prices.view`, the sums

## Mock-ups

How they look — read with [design](design.md). Behaviour stays as described above.

- [stock add a supply desktop](design/screens/stock/stock-add-a-supply-desktop.png)
- [stock add a supply phone](design/screens/stock/stock-add-a-supply-phone.png)
- [stock balances desktop](design/screens/stock/stock-balances-desktop.png)
- [stock balances phone](design/screens/stock/stock-balances-phone.png)
- [stock count desktop](design/screens/stock/stock-count-desktop.png)
- [stock count phone](design/screens/stock/stock-count-phone.png)
- [stock counts desktop](design/screens/stock/stock-counts-desktop.png)
- [stock counts phone](design/screens/stock/stock-counts-phone.png)
- [stock delivery to a guest desktop](design/screens/stock/stock-delivery-to-a-guest-desktop.png)
- [stock delivery to a guest phone](design/screens/stock/stock-delivery-to-a-guest-phone.png)
- [stock new request desktop](design/screens/stock/stock-new-request-desktop.png)
- [stock new request phone](design/screens/stock/stock-new-request-phone.png)
- [stock new shipment desktop](design/screens/stock/stock-new-shipment-desktop.png)
- [stock new shipment phone](design/screens/stock/stock-new-shipment-phone.png)
- [stock order for a request desktop](design/screens/stock/stock-order-for-a-request-desktop.png)
- [stock order for a request phone](design/screens/stock/stock-order-for-a-request-phone.png)
- [stock order to stock desktop](design/screens/stock/stock-order-to-stock-desktop.png)
- [stock order to stock phone](design/screens/stock/stock-order-to-stock-phone.png)
- [stock orders desktop](design/screens/stock/stock-orders-desktop.png)
- [stock orders phone](design/screens/stock/stock-orders-phone.png)
- [stock product at a point desktop](design/screens/stock/stock-product-at-a-point-desktop.png)
- [stock product at a point phone](design/screens/stock/stock-product-at-a-point-phone.png)
- [stock receive a shipment desktop](design/screens/stock/stock-receive-a-shipment-desktop.png)
- [stock receive a shipment phone](design/screens/stock/stock-receive-a-shipment-phone.png)
- [stock request from a guest desktop](design/screens/stock/stock-request-from-a-guest-desktop.png)
- [stock request from a guest phone](design/screens/stock/stock-request-from-a-guest-phone.png)
- [stock requests desktop](design/screens/stock/stock-requests-desktop.png)
- [stock requests phone](design/screens/stock/stock-requests-phone.png)
- [stock shipments desktop](design/screens/stock/stock-shipments-desktop.png)
- [stock shipments phone](design/screens/stock/stock-shipments-phone.png)
