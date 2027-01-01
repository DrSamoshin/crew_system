-- Whether, how and when an order is paid is read from its payment in order_transactions, so nothing asks a completed
-- guest's order for a method of its own (#1367). Only orders_payment_check changes, and only to ask less: no data
-- changes, and the version before, which still writes orders.payment_method, runs beside this one and after a rollback.
-- An order for a point or to stock still has no method. The column itself is dropped by a later task (#1370).
--
-- Down asks for the method again, so it first gives it to the guests' orders written without one, from their payment;
-- the open ones too, as the version before completes them without writing it. The day goes with it, so that Down of
-- 00047 and Up again fill the payments of these orders as well. See docs/operations/selling/orders.md#orders.

-- +goose Up
ALTER TABLE orders
    DROP CONSTRAINT orders_payment_check,
    ADD CONSTRAINT orders_payment_check CHECK (customer <> 'point' OR payment_method IS NULL);

-- +goose Down
UPDATE orders o SET payment_method = t.method, paid_on = COALESCE(o.paid_on, t.occurred_on)
FROM order_transactions t
WHERE t.order_id = o.id AND t.type = 'payment' AND o.customer = 'guest' AND o.payment_method IS NULL;

ALTER TABLE orders
    DROP CONSTRAINT orders_payment_check,
    ADD CONSTRAINT orders_payment_check CHECK (
        (customer <> 'point' OR payment_method IS NULL)
        AND (customer <> 'guest' OR status <> 'completed' OR payment_method IS NOT NULL));
