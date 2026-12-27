-- Orders to stock (#794, story #791): orders and order_lines with the columns an order to stock uses,
-- and stock_movements.order_id with the movement types made and used. The columns only a guest's order
-- uses (customer_id, payment_method, total, and the lines' snapshots, discount and refund columns) come
-- with guests' orders; order_attach_codes too. Who cancelled a completed order and when is read from
-- its cancelling movements, which carry user_id and created_at, so no column is added for it.
-- Expand only: two new tables, a nullable column and two more allowed values; the running version is
-- unaffected and no data is migrated. Nothing reads or writes them while orders_to_stock is off. Down
-- removes the movements of orders, then restores the type CHECK as it was and drops the column and the
-- two tables. See docs/operations/selling/orders.md and docs/operations/stock/stock-movements.md#types.

-- +goose Up
-- One document for everything that is made; with this story only to_stock is written.
CREATE TABLE orders (
    id           UUID PRIMARY KEY,
    -- Where it is made.
    point_id     UUID NOT NULL REFERENCES points (id),
    -- Restarts each day at each point; taken inside the insert.
    number       INTEGER NOT NULL CHECK (number > 0),
    -- The point's business day.
    occurred_on  DATE NOT NULL,
    type         VARCHAR(10) NOT NULL CHECK (type IN ('on_site', 'takeaway', 'to_stock')),
    -- point exactly for to_stock, and it is the point itself.
    customer     VARCHAR(10) NOT NULL CHECK (customer IN ('guest', 'point')),
    status       VARCHAR(12) NOT NULL CHECK (status IN ('open', 'assembled', 'completed', 'cancelled')),
    -- Null when a device did it.
    created_by   UUID REFERENCES users (id),
    completed_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL,
    updated_at   TIMESTAMPTZ NOT NULL,
    UNIQUE (point_id, occurred_on, number),
    CHECK ((type = 'to_stock') = (customer = 'point'))
);

-- What an order makes, line by line.
CREATE TABLE order_lines (
    id            UUID PRIMARY KEY,
    order_id      UUID NOT NULL REFERENCES orders (id),
    -- The order the lines are worked through in.
    position      INTEGER NOT NULL,
    product_id    UUID NOT NULL REFERENCES products (id),
    -- In the product's base unit. To stock: what was planned.
    quantity      NUMERIC(14, 4) NOT NULL CHECK (quantity > 0),
    -- To stock only: what was made, set at completion. May be zero.
    made_quantity NUMERIC(14, 4) CHECK (made_quantity >= 0),
    created_at    TIMESTAMPTZ NOT NULL
);

CREATE INDEX order_lines_order_id ON order_lines (order_id);

-- The order a movement belongs to: made and used of an order to stock, and their cancellations.
ALTER TABLE stock_movements
    ADD COLUMN order_id UUID REFERENCES orders (id),
    DROP CONSTRAINT stock_movements_type_check,
    ADD CONSTRAINT stock_movements_type_check
        CHECK (type IN ('supply', 'supply_cancelled', 'inventory', 'opening', 'made', 'used'));

-- +goose Down
-- The movements of orders go with the orders; a cancellation of one is a movement of the same order.
DELETE FROM stock_movements WHERE order_id IS NOT NULL;
ALTER TABLE stock_movements
    DROP CONSTRAINT stock_movements_type_check,
    ADD CONSTRAINT stock_movements_type_check
        CHECK (type IN ('supply', 'supply_cancelled', 'inventory', 'opening')),
    DROP COLUMN order_id;
DROP TABLE order_lines;
DROP TABLE orders;
