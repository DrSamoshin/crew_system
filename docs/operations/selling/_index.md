---
title: Selling
type: topic-index
tags: [crew_system, operations, selling, orders]
sources: []
related: [../_index.md, order.md, statuses.md, refunds.md, orders.md, ../catalog/pricing.md, ../stock/movements.md, ../transfers/shipment-and-receipt.md, ../schema.md]
updated: 2026-09-20
stable: false
---

# Selling

**One order for every kind of sale.** A guest at the counter, a business buying a case and a coffee
shop ordering from a kitchen are the same document with different counterparties — which is what
lets an internal movement be a sale rather than a mechanism of its own.

## Logic

- [order.md](order.md) — the counterparty, the lines, numbering, rounding, payment
- [statuses.md](statuses.md) — one chain forward, and which steps each kind of order walks
- [refunds.md](refunds.md) — refund rows, whether goods come back, and what a refund is dated

## Tables

- [orders, order_lines, order_attach_codes](orders.md) — the document, its lines and the code a
  guest scans
