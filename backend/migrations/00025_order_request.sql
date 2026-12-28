-- An order for a request (#922, story #803): orders.request_id ties an order to the request it makes
-- for, one order that is not cancelled per request, and order_lines.from_stock says how much of a line
-- is taken from stock and reserved; the rest is made. Expand only: two nullable columns and a partial
-- unique index; every existing order and line keeps them null, and nothing reads or writes them while
-- shipments is off. No contract step: an order without a request keeps them null. Down drops the index
-- and the two columns; once an order for a request exists it loses only that tie and the part from
-- stock, never an order or a line. See docs/operations/selling/orders.md and
-- docs/operations/selling/order.md#an-order-for-a-request.

-- +goose Up
ALTER TABLE orders
    ADD COLUMN request_id UUID REFERENCES requests (id);

-- One order that is not cancelled per request.
CREATE UNIQUE INDEX orders_request_key ON orders (request_id) WHERE request_id IS NOT NULL AND status <> 'cancelled';

ALTER TABLE order_lines
    ADD COLUMN from_stock NUMERIC(14, 4),
    ADD CONSTRAINT order_lines_from_stock_check CHECK (from_stock >= 0 AND from_stock <= quantity);

-- +goose Down
ALTER TABLE order_lines
    DROP COLUMN from_stock;
DROP INDEX orders_request_key;
ALTER TABLE orders
    DROP COLUMN request_id;
