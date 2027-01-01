-- The contract of 00047_order_transactions.sql (#1370): orders lose payment_method and paid_on, and order_lines lose
-- from_stock. Runs once the version that stopped writing them (#1367) is deployed: no running code names them.
-- requests.payment_method and requests.paid_on stay. See docs/operations/selling/orders.md.
--
-- Before the drop, the guests' orders that have no row in order_transactions get theirs, as 00047 filled it: the version
-- before the table may have written one after that fill, while the two ran side by side. An order that has its payment is
-- left as it is, so no sum of a past day or month changes. For the same reason a delivery completed between 00035 and
-- the release of sales, which has no day it was paid and is in no sum, still gets no payment, as in 00047; its method
-- stays in the audit record of its completion. Production holds none (the owner, 2027-01-01).
--
-- Down adds the columns again with their checks, from_stock empty, and fills the method and the day from the payments.
-- No money is lost: the rows keep it. A completed order without a payment, as such a delivery, comes back without a
-- method, and Down of 00048 then refuses. See docs/operations/selling/order-transactions.md.

-- +goose Up
-- The refunds first: an order that has no row yet is told by having none at all.
INSERT INTO order_transactions (id, order_id, point_id, type, amount, method, occurred_on, created_by, created_at)
SELECT gen_random_uuid(), o.id, o.point_id, 'refund', -sum(b.amount), o.payment_method, b.day, NULL,
       COALESCE(max(b.at), o.updated_at)
FROM (
    SELECT order_id, refunded_on AS day, total AS amount, created_at AS at
    FROM order_lines WHERE is_refund AND total IS NOT NULL
    UNION ALL
    SELECT id, delivery_refunded_on, delivery_price, NULL
    FROM orders WHERE delivery_refunded_on IS NOT NULL AND delivery_price IS NOT NULL
) b
JOIN orders o ON o.id = b.order_id
WHERE o.customer = 'guest' AND o.paid_on IS NOT NULL AND o.payment_method IS NOT NULL AND o.total IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM order_transactions t WHERE t.order_id = o.id)
GROUP BY o.id, o.point_id, o.payment_method, o.updated_at, b.day
HAVING sum(b.amount) > 0;

INSERT INTO order_transactions (id, order_id, point_id, type, amount, method, occurred_on, created_by, created_at)
SELECT gen_random_uuid(), o.id, o.point_id, 'payment', o.total, o.payment_method, o.paid_on, o.created_by, o.created_at
FROM orders o
WHERE o.customer = 'guest' AND o.paid_on IS NOT NULL AND o.payment_method IS NOT NULL AND o.total IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM order_transactions t WHERE t.order_id = o.id AND t.type = 'payment');

ALTER TABLE orders
    DROP CONSTRAINT orders_payment_check,
    DROP COLUMN payment_method,
    DROP COLUMN paid_on;

ALTER TABLE order_lines
    DROP CONSTRAINT order_lines_from_stock_check,
    DROP COLUMN from_stock;

-- +goose Down
ALTER TABLE order_lines
    ADD COLUMN from_stock NUMERIC(14, 4),
    ADD CONSTRAINT order_lines_from_stock_check CHECK (from_stock >= 0 AND from_stock <= quantity);

ALTER TABLE orders
    ADD COLUMN payment_method VARCHAR(20) CHECK (payment_method IN ('cash', 'card', 'transfer')),
    ADD COLUMN paid_on DATE,
    ADD CONSTRAINT orders_payment_check CHECK (customer <> 'point' OR payment_method IS NULL);

UPDATE orders o SET payment_method = t.method, paid_on = t.occurred_on
FROM order_transactions t
WHERE t.order_id = o.id AND t.type = 'payment' AND o.customer = 'guest';
