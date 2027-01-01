---
title: Selling
type: topic-index
tags: [crew_system, operations, selling, orders]
sources: []
related: [../_index.md, order.md, statuses.md, refunds.md, orders.md, ../catalog/pricing.md, ../stock/movements.md, ../transfers/shipment-and-receipt.md, ../schema.md, ../transfers/_index.md, tags.md, ../../web/sales.md, order-transactions.md]
updated: 2027-01-01
stable: false
---

# Selling

**One order for everything that is made** — a guest's coffee and a workshop's croissants are the same document:
ingredients and ready goods leave stock, and the result goes to a guest, to another point or into stock. Asking for goods and
the road they travel are in [requests and shipments](../transfers/_index.md).

Orders to stock and to ship are built with stock; selling to guests on site and to go comes after it, decided 2026-12-30.

## Logic

- [order.md](order.md) — four types, what an open order reserves, completing and income, the order to stock, a guest's lines and payment, numbering
- [statuses.md](statuses.md) — one chain forward, and which steps each type walks
- [tags.md](tags.md) — the organisation's own marks on orders
- [refunds.md](refunds.md) — refund rows, whether goods come back, and what a refund is dated

## Tables

- [orders, order_lines, order_tags, order_attach_codes](orders.md) — the document, its lines, its tags and the code a
  guest scans
- [order_transactions](order-transactions.md) — the money: payments above zero, refunds below
- [tags](tags.md#tags) — the list the tags come from
