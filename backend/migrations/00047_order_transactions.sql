-- The money of guests' orders in rows of its own (#1364): a payment of each order and a refund for each time money was
-- given back, with its own method. Expand only: a new table, filled from the orders there are; nothing existing changes.
-- orders.payment_method and orders.paid_on stay and are still written, so that the version before this one runs beside it
-- and after a rollback; nothing reads them any more, and a later task (#1370) gives their rows to the orders the version before wrote
-- after this migration, and then drops them.
--
-- The fill changes no sum of a past day or month: a payment of the order's total by its method on the day it was paid,
-- and a refund for each day something was given back, the delivery price included, by the same method. A delivery
-- completed between 00035 and the release of sales has no day it was paid and is in no sum of sales: it gets no payment.
-- Who gave money back is in the audit log, not in the order: created_by of a filled refund is null. Down drops the
-- table; the method of a refund, which it alone knows, is lost. See docs/operations/selling/order-transactions.md.

-- +goose Up
CREATE TABLE order_transactions (
    id          UUID PRIMARY KEY,
    order_id    UUID NOT NULL REFERENCES orders (id),
    -- The point of the order, so that a day is summed without it.
    point_id    UUID NOT NULL REFERENCES points (id),
    type        VARCHAR(10) NOT NULL CHECK (type IN ('payment', 'refund')),
    -- Of a payment zero or more, of a refund below zero.
    amount      NUMERIC(10, 2) NOT NULL,
    method      VARCHAR(20) NOT NULL CHECK (method IN ('cash', 'card', 'transfer')),
    -- The point's day the money was taken or given back.
    occurred_on DATE NOT NULL,
    -- Null when a device did it.
    created_by  UUID REFERENCES users (id),
    created_at  TIMESTAMPTZ NOT NULL,
    CONSTRAINT order_transactions_amount_check CHECK (
        CASE type WHEN 'payment' THEN amount >= 0 ELSE amount < 0 END)
);

-- An order has one payment.
CREATE UNIQUE INDEX order_transactions_payment_key ON order_transactions (order_id) WHERE type = 'payment';
CREATE INDEX order_transactions_order_idx ON order_transactions (order_id);
CREATE INDEX order_transactions_day_idx ON order_transactions (point_id, occurred_on);

INSERT INTO order_transactions (id, order_id, point_id, type, amount, method, occurred_on, created_by, created_at)
SELECT gen_random_uuid(), o.id, o.point_id, 'payment', o.total, o.payment_method, o.paid_on, o.created_by, o.created_at
FROM orders o
WHERE o.customer = 'guest' AND o.paid_on IS NOT NULL AND o.payment_method IS NOT NULL AND o.total IS NOT NULL;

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
WHERE o.customer = 'guest' AND o.payment_method IS NOT NULL
GROUP BY o.id, o.point_id, o.payment_method, o.updated_at, b.day
HAVING sum(b.amount) > 0;

-- +goose Down
DROP TABLE order_transactions;
