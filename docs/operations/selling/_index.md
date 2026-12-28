---
title: Selling
type: topic-index
tags: [crew_system, operations, selling, orders]
sources: []
related: [../_index.md, order.md, statuses.md, refunds.md, orders.md, ../catalog/pricing.md, ../stock/movements.md, ../transfers/shipment-and-receipt.md, ../schema.md, ../transfers/_index.md]
updated: 2026-12-28
stable: false
---

# Selling

**One order for everything that is made** — a guest's coffee and a workshop's croissants are the same document:
ingredients and ready goods leave stock, and the result goes to a guest, to another point or into stock. Asking for goods and
the road they travel are in [requests and shipments](../transfers/_index.md).

Orders to stock and to ship are built with stock; selling at a counter comes after it.

## Logic

- [order.md](order.md) — four types, what an open order reserves, completing and income, the order to stock, a guest's lines and payment, numbering
- [statuses.md](statuses.md) — one chain forward, and which steps each type walks
- [refunds.md](refunds.md) — refund rows, whether goods come back, and what a refund is dated

## Tables

- [orders, order_lines, order_attach_codes](orders.md) — the document, its lines and the code a
  guest scans
