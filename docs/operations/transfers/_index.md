---
title: Requests and Shipments
type: topic-index
tags: [crew_system, operations, transfers, requests, shipments, delivery]
sources: []
related: [../_index.md, shipment-and-receipt.md, ../selling/orders.md, ../stock/stock-movements.md, ../points/capabilities.md, ../catalog/pricing.md, ../schema.md, ../supply/_index.md, requests.md, shipments.md, ../selling/order.md, ../_todo.md, ../access/rights-and-roles.md, ../selling/_index.md, ../stock/_index.md, ../../web/stock.md, ../../first-feature.md]
updated: 2026-12-27
stable: false
---

# Requests and Shipments

Goods leaving one point's stock for another point, or for a guest. Discussed and decided 2026-12-26 and
2026-12-27; it replaces an internal shipment as a kind of order.

**An order makes, a shipment moves.** A shipment is work between stocks: it takes what already lies there,
wherever it came from. That is why it is a document of its own and not a status of an order.

```
request ──► plan ──► order to stock ──► stock ──► shipment ──► another point's stock
(may be absent)     (may be absent)                    └─────► a guest
```

Every step before the shipment may be absent. Croissants already baked are shipped with no order, and a
bag of beans goes to the neighbour with no request.

## Logic

- [requests.md](requests.md) — asking for goods, accepting it, and what a workshop has to make
- [shipment-and-receipt.md](shipment-and-receipt.md) — the reserve, the two steps, what a receipt does,
  who carries a shortage, and delivery to a guest

## Tables

- [requests, request_lines, shipments, shipment_lines](shipments.md)
