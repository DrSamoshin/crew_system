---
title: Stock
type: page
tags: [crew_system, web, ui, stock, supply, requests, orders, shipments, delivery]
sources: []
related: [_index.md, catalogue.md, costs.md, design.md, languages.md, ../operations/stock/_index.md, ../operations/stock/balances.md, ../operations/stock/inventory.md, ../operations/supply/supply.md, ../operations/selling/order.md, ../operations/transfers/_index.md, ../operations/transfers/requests.md, ../operations/transfers/shipment-and-receipt.md, ../operations/access/rights-and-roles.md, design/screens/stock/_index.md, ../first-feature.md, ../operations/stock/conversion.md, ../operations/supply/restocking.md, sales.md]
updated: 2027-01-01
stable: false
---

# Stock

A section of its own with seven tabs — **Balances, Requests, Orders, Shipments, Counts, Limits** for the point chosen at
the top, and **Purchasing** for all points at once; whoever has one point sees it at once. On a phone the tabs scroll sideways. What happens to goods is in
[stock](../operations/stock/_index.md). Drawn and gone through with the owner 2026-12-27.

The section is shown with `stock`, `inventory` or `purchasing` at any point; the first four tabs with `stock`, Counts with
`inventory`, Limits and Purchasing with `purchasing`. **Costs and sums appear only with `prices.view`** at the point; without it the columns are absent.
See [rights-and-roles](../operations/access/rights-and-roles.md#stock-and-the-catalogue).

## Balances

`/orgs/{org_id}/points/{point_id}/stock`

- **A row**: the product with its category, on hand, reserved, available, the [last price](../operations/stock/balances.md#the-last-price) of a
  kilogram, litre or piece and the sum at cost, which is by batches. Above the list, the sum of the whole stock at cost
- **Bought this month** stands beside that sum: the supplies dated in the current month at what was paid, without cancelled ones and without what own points sent. It says where the
  money went and is in nobody's profit. With `prices.view`, as every sum. Decided 2026-12-31
- **Search by name and by categories**, over the loaded list, on a phone too
- **Filters by the fields of a category**, as in the [catalogue](catalogue.md#filters-by-fields), on a phone too. Added 2026-12-31
- **What is below zero stands first**, and a banner names it. After it stands what is [low](../operations/supply/restocking.md#low), with
  the badge Low and nothing more: its limits and what is coming are seen in Low and on the product
- **All / Low** narrows the list to what is low, with how many there are. The price and cost columns then give way to the limits and
  what is coming: "Asked 32 l", "Ordered 32 l", "30 pcs from Kitchen Žirmūnai", with the unit on a phone too. When nothing is low, it says "Nothing is low", and
  under it "Limits are set on a product's page"; a search that finds nothing says so as in All. **Ask to restock** opens the request with what is offered; it
  needs `stock.edit`
- **A row opens the product at this point** (`.../stock/{product_id}`): its batches with their prices, which orders reserve it, its
  movements. "Reserved by" stands first, with the order, for whom, whether it takes the product or makes something of it, since when and the quantity; a row opens the order, and
  the section is absent when nothing is reserved. A batch's price is changed there with `prices.edit`, and a supply is cancelled there, confirmed, while
  the product was not counted since. A batch says since when it is there; each movement says what was on hand after it, counted
  back from today's balance in the order movements were entered
- **VAT beside the price** of a supply and of a batch, when the organisation pays it — see
  [where a rate is entered](../operations/economics/point-economics.md#vat)
- **While the organisation pays VAT, three sums say "with VAT"**: the whole stock at cost, Bought this month, and the sum at cost of a product on its page. Everyone
  who sees the sums reads it, with `prices.view` alone too, so whoever sees the prices also learns that VAT is paid. Without VAT the words are absent. Decided 2027-01-01
- **Add a supply**: what came, how much and in which unit, the price for all of it or per unit, the date — today by
  default. It shows what is there now, the price per unit it comes to and the last one. "Add and enter another"
  keeps the form open for the next line of a delivery
- **Convert**, with `stock.edit`: one ingredient [becomes another](../operations/stock/conversion.md). What is taken with how much is
  available, the quantity, what it becomes, how much comes out — filled in from what is inside the pack, or with the same quantity, and
  corrected by hand — and the date. Above what is available the field says so and Convert is disabled. Opened from a product, that
  product is what is taken. "Convert and enter another" keeps the form open, on a phone as for a supply
- **With `prices.view` the form says what it costs**: the sum that moves and the price per unit it comes to; without it the line is absent
- **In what came and went** a conversion stands at both products, "Converted into Coffee for drinks, main" and "Converted from Kenya
  Nyeri, 1 kg", with Cancel, confirmed, while it is [possible](../operations/stock/conversion.md#a-mistake); the refusal names what is in the
  way. A cancelled one is shown as a cancelled supply is

### Ask to restock

The products that are [offered](../operations/supply/restocking.md#low), each with what is available, its limits and the quantity up to the upper one. A line is changed,
removed, and any ingredient added; a comment. When a request is still open, the form says that the lines are added to it.
"Ask" sends it.

### Limits of a product

On the page of a product at a point its minimum and upper figure stand under the name, "not set" without them. With `purchasing.edit`
Change opens the two fields. Emptying both removes them.

## Requests

`/orgs/{org_id}/points/{point_id}/requests`

- **Restocking**, at the top while there is anything: the [lines the point asked for](../operations/supply/restocking.md#a-restock-request), with who and when, the
  quantity, the status — Waiting, Requested from a point with how far it has got, Ordered, Declined with the reason — and the step:
  Withdraw while it waits, **Receive** once ordered. A requested one has no step: its request stands in the list below. Received, declined and withdrawn ones go behind the switch of the list below
- **Receive** opens [Add a supply](#balances) with the product and the quantity filled in and the price empty. When less came than was ordered, it asks
  whether the rest is still coming
- **To make**, above the list at a point that works to stock or ships: for a chosen day each product, how much was ordered, in
  which orders, how much of it is from stock and what is left to make. A row opens the orders it comes from
- **The list**: from whom or to whom, for which day, what, the status and the next step — Accept and Decline while it is new,
  Open the order once accepted: a guest's opens in [Sales](sales.md#an-order), another point's here. Decided 2026-12-31. Its status then says how far the order has got: being made, ready, on the way, received, not
  accepted. Open ones first; those received, not accepted, declined and cancelled behind a switch. A received one shows what
  was asked and, on a line where it differs, what came: "30, 25 came". A declined one shows its reason
- **An accepted one whose order was cancelled** has Open an order and Decline
- **One's own new request** has Change and Cancel
- **New request**: who asks — this point or, with `sales.edit`, a guest — which point is asked, of those that ship, for which day, products with what
  is left here, a comment. For a guest a name, a telephone, an address, the external prices, the delivery price, and
  the payment: not paid yet, cash, card or transfer. **Accept** of an unpaid one asks how it was paid; a paid one has no Decline and
  no Cancel

## Orders

`/orgs/{org_id}/points/{point_id}/orders`

Shown at a point with the order type Shipment or To stock: orders to stock and for other points. **Orders of guests, deliveries
included, are in [Sales](sales.md)** since 2026-12-30. The list: number, day, for whom, who opened it, what, ordered and made,
status, with the filters All, Open, Completed, Cancelled, and All types, Shipment, To stock. An order of several products has
them one under another in its row. With `prices.view` a completed one shows its material cost.

- **An order** has its type and for whom at the top, both changed while it is open. Each line of one to ship: what was asked when it
  came from a request, the quantity, how much is from stock and what is left to make. For a product without a
  recipe the rest is not to make but missing, in red: "4 missing, to buy". A line of one to stock: the planned and the made
  quantity
- **What leaves stock** to make the rest, with what is on hand and what stays. What is short is first, in red, with a warning;
  Complete stays enabled
- **Costs on an order**, with `prices.view`: of each ingredient, of one piece and in total. An open order shows an estimate at the
  prices of its ingredients, a completed one what its products came in at. **What it brings**: the sum at internal prices, with `prices.view`
- **Complete the order** asks nothing more. It is disabled, with the reason, while a line that is taken from stock is not all there
  or a product without a recipe is missing
- **A completed order to ship** names its shipment and its status. It has **Ship again** when the
  shipment was cancelled or not accepted and something is not refunded
- **Refunds** the system made for a shortage are listed under the order, and the list shows it as Refunded or Partly refunded. A
  guest's refund is in [Sales](sales.md#refund)
- **A new order** has the same layout: the type first, of those the point works with, then the day, for which point, and the products. Two buttons, Open the order and Complete the
  order
- **Cancel** is on an open order, and on a completed one to stock while it is still
  [possible](../operations/selling/order.md#cancelling-a-completed-order-to-stock); the refusal names what is in the way

## Shipments

`/orgs/{org_id}/points/{point_id}/shipments`

- **The list, in and out**: from whom or to whom, by which order, what, the status, since when, the next step —
  Send for a ready one, Receive for one coming here, Delivered and Not accepted for a guest's, the second confirmed. One on the
  way for more than a day is first, with a banner. Filters: Open, Received, Cancelled — with those not accepted — and In and out,
  In, Out. The day it is needed is shown
- **None is made here**: a shipment appears when an order is completed
- **A row opens the shipment** in a drawer: its lines, never changed, a link to the order at the sending point, Cancel, confirmed.
  A guest's name, telephone, address and comment are corrected there until it leaves
- **A received one** shows what came, with what was sent beside a line where it is less; Since is then the day it was received
  or cancelled. In its drawer each line has both quantities and, with `prices.view` at the point looking, the sum, per line and in
  total: the same figure at both points. The sender's profit is only in the month report
- **Receive**: what was sent and what came, filled with what was sent. Less than sent is a warning that the rest is refunded and
  lost to the sender. With `prices.view` each line and the total say what the point pays, for what it receives
- **Cancel** is on a shipment of one's own, while it is not received. The confirmation says that the order stays completed, and can
  be shipped again or refunded

## Limits

`/orgs/{org_id}/points/{point_id}/limits`

The [limits](../operations/supply/restocking.md#limits) of everything the point keeps in stock: the ingredients and consumables with
what is available and two fields each, minimum and up to; search, a category, and "Not set only". Each row saves itself, as a count
does; with one field filled the row says that the other is needed. Seen with `purchasing.view`, changed with `purchasing.edit`. One
product at every point is set on [its card](catalogue.md#a-card). A tab of its own since 2026-12-31, before that a page opened from
Purchasing.

## Purchasing

`/orgs/{org_id}/purchasing`

All points where the reader holds `purchasing`, without the choice of a point; a filter narrows them to one.

- **To decide**: the waiting lines, grouped by product with the sum. Under a product, a line for each point: what is available
  there with its limits, how much was asked, by whom and when. Beside the product, what is available at the points that can ship it
- **A decision** is made for one line at the line, or for several that are ticked: **Ordered, From a point, Decline**. The quantity is corrected
  in place before it
- **From a point** asks which point, with what is available there, and the day it is needed. It says how many requests it makes: one for
  each asking point. A point that ships only some of the products is offered too; when no other ships any, it says "No other point
  ships these products" and nothing can be sent
- **Decline** asks for a reason, which may be left empty
- **Coming**: what is ordered or requested and has not come, by point, with since when; Take back on an ordered one while nothing came
- **Done**: received and declined lines, the latest first
- With `view` alone there are no steps

## Counts

`/orgs/{org_id}/points/{point_id}/counts`

The list: day, the whole stock or a category, who, how many products were counted, the sum of the difference or
"Opening stock" of an applied one, open or applied. An open one shows no sum in the list: half a count says nothing. A count says when the point was last counted. **"Of how many" is shown only
while a count is open**, "9 of 10": an applied one says how many were counted and nothing else, since the catalogue has
changed since. Decided 2026-12-27.

- **New count**: the whole stock or a category, and the day — today or an earlier one. Whoever counts is offered the
  categories without the right to the catalogue
- **A count**: each product with a field for what was found. What should be there, the difference and its cost
  appear only once a quantity is entered. An empty field is "Not counted" and is left as it is. What is ready to be shipped is named under the
  product, "100 pcs ready to ship, not to be counted", also before a quantity is entered; what should be there is already without it. It saves itself
- **Apply the count** confirms with how many products were not counted and, with `prices.view`, the sums

## Mock-ups

How they look — read with [design](design.md). Behaviour stays as described above.

- [stock add a supply desktop](design/screens/stock/stock-add-a-supply-desktop.png)
- [stock add a supply phone](design/screens/stock/stock-add-a-supply-phone.png)
- [stock add a supply with vat desktop](design/screens/stock/stock-add-a-supply-with-vat-desktop.png)
- [stock add a supply with vat phone](design/screens/stock/stock-add-a-supply-with-vat-phone.png)
- [stock ask to restock desktop](design/screens/stock/stock-ask-to-restock-desktop.png)
- [stock ask to restock phone](design/screens/stock/stock-ask-to-restock-phone.png)
- [stock balances desktop](design/screens/stock/stock-balances-desktop.png)
- [stock balances phone](design/screens/stock/stock-balances-phone.png)
- [stock balances with filters desktop](design/screens/stock/stock-balances-with-filters-desktop.png)
- [stock balances with filters phone](design/screens/stock/stock-balances-with-filters-phone.png)
- [stock convert desktop](design/screens/stock/stock-convert-desktop.png)
- [stock convert phone](design/screens/stock/stock-convert-phone.png)
- [stock count desktop](design/screens/stock/stock-count-desktop.png)
- [stock count phone](design/screens/stock/stock-count-phone.png)
- [stock counts desktop](design/screens/stock/stock-counts-desktop.png)
- [stock counts phone](design/screens/stock/stock-counts-phone.png)
- [stock limits desktop](design/screens/stock/stock-limits-desktop.png)
- [stock limits phone](design/screens/stock/stock-limits-phone.png)
- [stock low in stock desktop](design/screens/stock/stock-low-in-stock-desktop.png)
- [stock low in stock phone](design/screens/stock/stock-low-in-stock-phone.png)
- [stock new request desktop](design/screens/stock/stock-new-request-desktop.png)
- [stock new request phone](design/screens/stock/stock-new-request-phone.png)
- [stock order for a request desktop](design/screens/stock/stock-order-for-a-request-desktop.png)
- [stock order for a request phone](design/screens/stock/stock-order-for-a-request-phone.png)
- [stock order to stock desktop](design/screens/stock/stock-order-to-stock-desktop.png)
- [stock order to stock phone](design/screens/stock/stock-order-to-stock-phone.png)
- [stock orders desktop](design/screens/stock/stock-orders-desktop.png)
- [stock orders phone](design/screens/stock/stock-orders-phone.png)
- [stock product at a point desktop](design/screens/stock/stock-product-at-a-point-desktop.png)
- [stock product at a point phone](design/screens/stock/stock-product-at-a-point-phone.png)
- [stock purchasing desktop](design/screens/stock/stock-purchasing-desktop.png)
- [stock purchasing phone](design/screens/stock/stock-purchasing-phone.png)
- [stock receive a shipment desktop](design/screens/stock/stock-receive-a-shipment-desktop.png)
- [stock receive a shipment phone](design/screens/stock/stock-receive-a-shipment-phone.png)
- [stock receive what was ordered desktop](design/screens/stock/stock-receive-what-was-ordered-desktop.png)
- [stock receive what was ordered phone](design/screens/stock/stock-receive-what-was-ordered-phone.png)
- [stock request from a guest desktop](design/screens/stock/stock-request-from-a-guest-desktop.png)
- [stock request from a guest phone](design/screens/stock/stock-request-from-a-guest-phone.png)
- [stock requests desktop](design/screens/stock/stock-requests-desktop.png)
- [stock requests phone](design/screens/stock/stock-requests-phone.png)
- [stock restocking of a point desktop](design/screens/stock/stock-restocking-of-a-point-desktop.png)
- [stock restocking of a point phone](design/screens/stock/stock-restocking-of-a-point-phone.png)
- [stock shipments desktop](design/screens/stock/stock-shipments-desktop.png)
- [stock shipments phone](design/screens/stock/stock-shipments-phone.png)
- [stock take from a point desktop](design/screens/stock/stock-take-from-a-point-desktop.png)
- [stock take from a point phone](design/screens/stock/stock-take-from-a-point-phone.png)
