-- Requests and shipments (#805, story #803): requests and request_lines, goods asked for by a point or
-- a guest; shipments and shipment_lines, goods leaving a point's stock; stock_movements.shipment_id
-- with the movement types transfer_in, transfer_out and sale.
-- Expand only: four new tables, a nullable column and three more allowed values; the running version
-- is unaffected and no data is migrated. Nothing reads or writes them while shipments is off. Down
-- restores the type CHECK as it was and drops the column and the four tables; once a movement of a new
-- type exists the CHECK refuses it, and Down fails without losing anything. See
-- docs/operations/transfers/shipments.md and docs/operations/stock/stock-movements.md#types.

-- +goose Up
-- Goods asked for, by another point of the organisation or by a guest.
CREATE TABLE requests (
    id                UUID PRIMARY KEY,
    -- The point that is asked.
    point_id          UUID NOT NULL REFERENCES points (id),
    customer          VARCHAR(10) NOT NULL CHECK (customer IN ('point', 'guest')),
    -- Set only for a point: another point of the same organisation.
    customer_point_id UUID REFERENCES points (id),
    -- Set only for a guest, with the four below.
    guest_name        VARCHAR(100),
    guest_phone       VARCHAR(30),
    guest_address     VARCHAR(300),
    delivery_price    NUMERIC(10, 2),
    -- Null until paid.
    payment_method    VARCHAR(20) CHECK (payment_method IN ('cash', 'card', 'transfer')),
    -- The asked point's day.
    needed_on         DATE NOT NULL,
    comment           VARCHAR(500),
    status            VARCHAR(12) NOT NULL CHECK (status IN ('new', 'accepted', 'done', 'declined', 'cancelled')),
    decline_reason    VARCHAR(300),
    created_by        UUID NOT NULL REFERENCES users (id),
    created_at        TIMESTAMPTZ NOT NULL,
    updated_at        TIMESTAMPTZ NOT NULL,
    -- The asking point only for a point, and not the asked point.
    CHECK (customer = 'point' OR customer_point_id IS NULL),
    CHECK (customer_point_id IS NULL OR customer_point_id <> point_id),
    -- A guest's fields only for a guest.
    CHECK (customer = 'guest' OR (guest_name IS NULL AND guest_phone IS NULL AND guest_address IS NULL
        AND delivery_price IS NULL AND payment_method IS NULL)),
    -- A guest's request is not accepted or done unpaid.
    CHECK (customer <> 'guest' OR status NOT IN ('accepted', 'done') OR payment_method IS NOT NULL)
);

-- What a request asks for.
CREATE TABLE request_lines (
    id          UUID PRIMARY KEY,
    request_id  UUID NOT NULL REFERENCES requests (id),
    product_id  UUID NOT NULL REFERENCES products (id),
    -- In the base unit.
    quantity    NUMERIC(14, 4) NOT NULL CHECK (quantity > 0),
    -- A guest's only: the external price when the line was added.
    unit_price  NUMERIC(10, 2),
    created_at  TIMESTAMPTZ NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL,
    UNIQUE (request_id, product_id)
);

-- Goods leaving a point's stock: to another point, or delivered to a guest.
CREATE TABLE shipments (
    id                UUID PRIMARY KEY,
    -- The sender.
    point_id          UUID NOT NULL REFERENCES points (id),
    -- Null when nobody asked.
    request_id        UUID REFERENCES requests (id),
    customer          VARCHAR(10) NOT NULL CHECK (customer IN ('point', 'guest')),
    customer_point_id UUID REFERENCES points (id),
    guest_name        VARCHAR(100),
    guest_phone       VARCHAR(30),
    guest_address     VARCHAR(300),
    delivery_price    NUMERIC(10, 2),
    payment_method    VARCHAR(20) CHECK (payment_method IN ('cash', 'card', 'transfer')),
    comment           VARCHAR(500),
    status            VARCHAR(12) NOT NULL CHECK (status IN ('ready', 'on_the_way', 'received', 'cancelled')),
    dispatched_at     TIMESTAMPTZ,
    -- The sender's day, on which its movements and its income stand.
    received_on       DATE,
    received_by       UUID REFERENCES users (id),
    created_by        UUID NOT NULL REFERENCES users (id),
    created_at        TIMESTAMPTZ NOT NULL,
    updated_at        TIMESTAMPTZ NOT NULL,
    -- The receiving point only for a point; a guest's fields only for a guest.
    CHECK (customer = 'point' OR customer_point_id IS NULL),
    CHECK (customer = 'guest' OR (guest_name IS NULL AND guest_phone IS NULL AND guest_address IS NULL
        AND delivery_price IS NULL AND payment_method IS NULL)),
    -- A guest's shipment is not on the way or received unpaid.
    CHECK (customer <> 'guest' OR status NOT IN ('on_the_way', 'received') OR payment_method IS NOT NULL)
);

-- One shipment of a request that is not cancelled.
CREATE UNIQUE INDEX shipments_request_key ON shipments (request_id) WHERE status <> 'cancelled';

-- What a shipment carries.
CREATE TABLE shipment_lines (
    id                UUID PRIMARY KEY,
    shipment_id       UUID NOT NULL REFERENCES shipments (id),
    product_id        UUID NOT NULL REFERENCES products (id),
    -- What is sent, in the base unit.
    quantity          NUMERIC(14, 4) NOT NULL CHECK (quantity > 0),
    -- Null until received; never above what was sent.
    accepted_quantity NUMERIC(14, 4) CHECK (accepted_quantity <= quantity),
    -- A guest's only: the external price.
    unit_price        NUMERIC(10, 2),
    created_at        TIMESTAMPTZ NOT NULL,
    updated_at        TIMESTAMPTZ NOT NULL,
    UNIQUE (shipment_id, product_id)
);

-- The shipment a movement belongs to: transfer_out and transfer_in between points, sale to a guest.
ALTER TABLE stock_movements
    ADD COLUMN shipment_id UUID REFERENCES shipments (id),
    DROP CONSTRAINT stock_movements_type_check,
    ADD CONSTRAINT stock_movements_type_check
        CHECK (type IN ('supply', 'supply_cancelled', 'inventory', 'opening', 'made', 'used',
                        'transfer_in', 'transfer_out', 'sale'));

-- +goose Down
ALTER TABLE stock_movements
    DROP CONSTRAINT stock_movements_type_check,
    ADD CONSTRAINT stock_movements_type_check
        CHECK (type IN ('supply', 'supply_cancelled', 'inventory', 'opening', 'made', 'used')),
    DROP COLUMN shipment_id;
DROP TABLE shipment_lines;
DROP TABLE shipments;
DROP TABLE request_lines;
DROP TABLE requests;
