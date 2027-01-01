---
title: Requests and Shipments
type: topic-index
tags: [crew_system, operations, transfers, requests, shipments, delivery]
sources: []
related: [../_index.md, shipment-and-receipt.md, ../selling/orders.md, ../stock/stock-movements.md, ../points/capabilities.md, ../catalog/pricing.md, ../schema.md, ../supply/_index.md, requests.md, shipments.md, ../selling/order.md, ../_todo.md, ../access/rights-and-roles.md, ../selling/_index.md, ../stock/_index.md, ../../web/stock.md, ../../first-feature.md]
updated: 2027-01-01
stable: false
---

# Requests and Shipments

Goods leaving one point's stock for another point, or for a guest. Discussed and decided 2026-12-26 and
2026-12-27; it replaces an internal shipment as a kind of order.

**A request wishes, an order makes and is paid, a shipment moves.** Decided 2026-12-28.

```
request ──────► order ──────► shipment ──► another point's stock
(may be absent)   │  (if handed over so)└─► a guest
                  └─► stock, for the next orders
```

The request may be absent: a bag of beans for the neighbour is an order without one. There is no shipment without an order.

## Logic

- [requests.md](requests.md) — asking for goods, accepting it, and what is ordered from a point
- [shipment-and-receipt.md](shipment-and-receipt.md) — its road, what a receipt does,
  who carries a shortage, and delivery to a guest

## Tables

- [requests, request_lines, shipments, shipment_lines](shipments.md)
