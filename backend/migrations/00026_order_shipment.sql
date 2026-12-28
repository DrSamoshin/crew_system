-- The order type Shipment, orders to ship and refunds, requests and shipments remade (#936, story #803),
-- the model settled 2026-12-28: a request is a wish and is never paid, an order of the type shipment
-- carries to whom, the guest, the day needed, the payment, the income and its refunds, and a shipment
-- is the road of one completed order. Builds on 00025_order_request.sql, which stays as it is.
--
-- Expand only on points, orders, order_lines and stock_movements, which hold data: new nullable columns
-- or columns with a default, one more allowed value in each type CHECK, and the customer CHECK relaxed so
-- every existing row still passes. The only data written is completed_on = occurred_on on every order to
-- stock that was completed (a completed one cancelled later included). The running version ignores the
-- new columns; no contract step.
--
-- requests, request_lines, shipments and shipment_lines are changed in place: the shipments flag is off
-- and production holds no rows in them. Up refuses (fails) while any row exists in requests or
-- shipments, so it never loses data.
--
-- Down drops the new columns and restores the checks and the dropped columns as 00023-00025 made them;
-- it fails, losing nothing, once an order of the type shipment or a refund movement exists (an accepted
-- request always has such an order).
--
-- completed_on is written here once, for the orders to stock completed so far; the code that completes
-- an order to stock does not write it yet. See
-- docs/operations/selling/orders.md, docs/operations/transfers/shipments.md,
-- docs/operations/points/points.md and docs/operations/stock/stock-movements.md#types.

-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM requests) OR EXISTS (SELECT 1 FROM shipments) THEN
        RAISE EXCEPTION 'requests or shipments hold rows; they are remade in place only while empty';
    END IF;
END
$$;
-- +goose StatementEnd

-- Sends goods to other points and guests, and may be asked for them.
ALTER TABLE points
    ADD COLUMN orders_shipment BOOLEAN NOT NULL DEFAULT false;

ALTER TABLE orders
    DROP CONSTRAINT orders_type_check,
    ADD CONSTRAINT orders_type_check CHECK (type IN ('on_site', 'takeaway', 'shipment', 'to_stock')),
    -- to_stock is for the point itself, on site and takeaway for a guest, a shipment for either.
    DROP CONSTRAINT orders_check,
    ADD CONSTRAINT orders_customer_type_check CHECK (
        (type = 'to_stock' AND customer = 'point')
        OR (type IN ('on_site', 'takeaway') AND customer = 'guest')
        OR type = 'shipment'),
    -- Set exactly for a shipment to a point; same organisation, checked by the API.
    ADD COLUMN customer_point_id    UUID REFERENCES points (id),
    -- Set exactly for a shipment to a guest; corrected until the shipment leaves.
    ADD COLUMN guest_name           VARCHAR(100),
    ADD COLUMN guest_phone          VARCHAR(30),
    ADD COLUMN guest_address        VARCHAR(300),
    -- Of a shipment to a guest; may be zero.
    ADD COLUMN delivery_price       NUMERIC(10, 2),
    -- The day the delivery price was given back, whole.
    ADD COLUMN delivery_refunded_on DATE,
    -- The day it is needed, of a shipment.
    ADD COLUMN needed_on            DATE,
    ADD COLUMN comment              VARCHAR(500),
    -- One per order, set when a guest's order is completed; always null for a point.
    ADD COLUMN payment_method       VARCHAR(20) CHECK (payment_method IN ('cash', 'card', 'transfer')),
    -- The sum of rounded lines, with the delivery price; for another point the internal price, set at
    -- completion. Null for to_stock.
    ADD COLUMN total                NUMERIC(10, 2),
    -- The point's day its movements and its income stand on; of an order to stock its occurred_on.
    ADD COLUMN completed_on         DATE,
    ADD CONSTRAINT orders_customer_point_check CHECK (
        (customer_point_id IS NOT NULL) = (type = 'shipment' AND customer = 'point')
        AND (customer_point_id IS NULL OR customer_point_id <> point_id)),
    ADD CONSTRAINT orders_guest_check CHECK (
        CASE WHEN type = 'shipment' AND customer = 'guest'
            THEN guest_name IS NOT NULL AND guest_phone IS NOT NULL AND guest_address IS NOT NULL
            ELSE guest_name IS NULL AND guest_phone IS NULL AND guest_address IS NULL
                AND delivery_price IS NULL AND delivery_refunded_on IS NULL
        END),
    ADD CONSTRAINT orders_needed_on_check CHECK (type = 'shipment' OR needed_on IS NULL),
    ADD CONSTRAINT orders_payment_check CHECK (
        (customer <> 'point' OR payment_method IS NULL)
        AND (customer <> 'guest' OR status <> 'completed' OR payment_method IS NOT NULL)),
    ADD CONSTRAINT orders_total_check CHECK (type <> 'to_stock' OR total IS NULL);

UPDATE orders SET completed_on = occurred_on WHERE type = 'to_stock' AND completed_at IS NOT NULL;

ALTER TABLE order_lines
    -- Snapshot: the price of the line.
    ADD COLUMN unit_price        NUMERIC(10, 2),
    -- For another point: the internal price of the batches it took, set at completion.
    ADD COLUMN total             NUMERIC(10, 2),
    ADD COLUMN is_refund         BOOLEAN NOT NULL DEFAULT false,
    -- Set on a refund row: the line it gives back.
    ADD COLUMN original_line_id  UUID REFERENCES order_lines (id),
    -- Only on a refund row, only for a stored product.
    ADD COLUMN returned_to_stock BOOLEAN,
    -- Only on a refund row: the point's day it is dated.
    ADD COLUMN refunded_on       DATE,
    ADD CONSTRAINT order_lines_refund_check CHECK (
        is_refund = (original_line_id IS NOT NULL)
        AND (is_refund OR (returned_to_stock IS NULL AND refunded_on IS NULL))
        AND (NOT is_refund OR refunded_on IS NOT NULL));

-- Goods returned with a refund.
ALTER TABLE stock_movements
    DROP CONSTRAINT stock_movements_type_check,
    ADD CONSTRAINT stock_movements_type_check
        CHECK (type IN ('supply', 'supply_cancelled', 'inventory', 'opening', 'made', 'used',
                        'transfer_in', 'transfer_out', 'sale', 'refund'));

-- A request is a wish: never paid; how far an accepted one has got is read from its order and shipment.
-- Dropping payment_method drops the CHECKs that read it, among them the guest-only one, made again
-- without it.
ALTER TABLE requests
    DROP CONSTRAINT requests_not_accepted_guest_check,
    DROP CONSTRAINT requests_status_check,
    DROP COLUMN payment_method,
    ADD CONSTRAINT requests_status_check CHECK (status IN ('new', 'accepted', 'declined', 'cancelled')),
    -- A guest's fields only for a guest.
    ADD CONSTRAINT requests_guest_check CHECK (customer = 'guest' OR (guest_name IS NULL AND guest_phone IS NULL
        AND guest_address IS NULL AND delivery_price IS NULL));

-- A shipment is the road of a completed order of the type shipment: to whom, the guest, the payment and
-- the comment are on the order. Dropping the columns drops the CHECKs that read them.
DROP INDEX shipments_request_key;
ALTER TABLE shipments
    DROP COLUMN request_id,
    DROP COLUMN customer,
    DROP COLUMN customer_point_id,
    DROP COLUMN guest_name,
    DROP COLUMN guest_phone,
    DROP COLUMN guest_address,
    DROP COLUMN delivery_price,
    DROP COLUMN payment_method,
    DROP COLUMN comment,
    -- A completed order of the type shipment of this point; checked by the API. Not accepted, a guest's
    -- only, is read from the order now, so it is checked by the API too: dropping customer drops
    -- shipments_not_accepted_guest_check.
    ADD COLUMN order_id UUID NOT NULL REFERENCES orders (id);

-- One live shipment of an order.
CREATE UNIQUE INDEX shipments_order_key ON shipments (order_id) WHERE status NOT IN ('cancelled', 'not_accepted');

-- No price: what the goods are worth is on the order's lines.
ALTER TABLE shipment_lines
    DROP COLUMN unit_price;

-- +goose Down
-- The type CHECKs come back first: an order of the type shipment or a refund movement refuses them, and
-- Down fails before anything is dropped.
ALTER TABLE orders
    DROP CONSTRAINT orders_type_check,
    ADD CONSTRAINT orders_type_check CHECK (type IN ('on_site', 'takeaway', 'to_stock')),
    DROP CONSTRAINT orders_customer_type_check,
    ADD CONSTRAINT orders_check CHECK ((type = 'to_stock') = (customer = 'point'));

ALTER TABLE stock_movements
    DROP CONSTRAINT stock_movements_type_check,
    ADD CONSTRAINT stock_movements_type_check
        CHECK (type IN ('supply', 'supply_cancelled', 'inventory', 'opening', 'made', 'used',
                        'transfer_in', 'transfer_out', 'sale'));

ALTER TABLE shipment_lines
    ADD COLUMN unit_price NUMERIC(10, 2);

-- As 00023_shipments.sql and 00024_not_accepted.sql made it. Shipments are written only for orders of
-- the type shipment, which the type CHECK above refuses, so the NOT NULL column meets an empty table; a
-- stray row would make it fail, losing nothing.
DROP INDEX shipments_order_key;
ALTER TABLE shipments
    DROP COLUMN order_id,
    ADD COLUMN request_id        UUID REFERENCES requests (id),
    ADD COLUMN customer          VARCHAR(10) NOT NULL CHECK (customer IN ('point', 'guest')),
    ADD COLUMN customer_point_id UUID REFERENCES points (id),
    ADD COLUMN guest_name        VARCHAR(100),
    ADD COLUMN guest_phone       VARCHAR(30),
    ADD COLUMN guest_address     VARCHAR(300),
    ADD COLUMN delivery_price    NUMERIC(10, 2),
    ADD COLUMN payment_method    VARCHAR(20) CHECK (payment_method IN ('cash', 'card', 'transfer')),
    ADD COLUMN comment           VARCHAR(500),
    ADD CONSTRAINT shipments_check CHECK (customer = 'point' OR customer_point_id IS NULL),
    ADD CONSTRAINT shipments_check1 CHECK (customer = 'guest' OR (guest_name IS NULL AND guest_phone IS NULL
        AND guest_address IS NULL AND delivery_price IS NULL AND payment_method IS NULL)),
    ADD CONSTRAINT shipments_check2 CHECK (customer <> 'guest' OR status NOT IN ('on_the_way', 'received')
        OR payment_method IS NOT NULL),
    ADD CONSTRAINT shipments_not_accepted_guest_check CHECK (customer = 'guest' OR status <> 'not_accepted');
CREATE UNIQUE INDEX shipments_request_key ON shipments (request_id) WHERE status <> 'cancelled';

-- As 00023_shipments.sql and 00024_not_accepted.sql made it. Every status of the new CHECK is allowed by
-- the old one; an accepted guest's request, which has no payment, is refused by requests_check3, but
-- accepting opens an order of the type shipment, so the type CHECK above has already failed Down.
ALTER TABLE requests
    DROP CONSTRAINT requests_guest_check,
    DROP CONSTRAINT requests_status_check,
    ADD COLUMN payment_method VARCHAR(20) CHECK (payment_method IN ('cash', 'card', 'transfer')),
    ADD CONSTRAINT requests_status_check
        CHECK (status IN ('new', 'accepted', 'done', 'declined', 'cancelled', 'not_accepted')),
    ADD CONSTRAINT requests_not_accepted_guest_check CHECK (customer = 'guest' OR status <> 'not_accepted'),
    ADD CONSTRAINT requests_check2 CHECK (customer = 'guest' OR (guest_name IS NULL AND guest_phone IS NULL
        AND guest_address IS NULL AND delivery_price IS NULL AND payment_method IS NULL)),
    ADD CONSTRAINT requests_check3 CHECK (customer <> 'guest' OR status NOT IN ('accepted', 'done')
        OR payment_method IS NOT NULL);

ALTER TABLE order_lines
    DROP COLUMN unit_price,
    DROP COLUMN total,
    DROP COLUMN is_refund,
    DROP COLUMN original_line_id,
    DROP COLUMN returned_to_stock,
    DROP COLUMN refunded_on;

ALTER TABLE orders
    DROP COLUMN customer_point_id,
    DROP COLUMN guest_name,
    DROP COLUMN guest_phone,
    DROP COLUMN guest_address,
    DROP COLUMN delivery_price,
    DROP COLUMN delivery_refunded_on,
    DROP COLUMN needed_on,
    DROP COLUMN comment,
    DROP COLUMN payment_method,
    DROP COLUMN total,
    DROP COLUMN completed_on;

ALTER TABLE points
    DROP COLUMN orders_shipment;
