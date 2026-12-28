-- The contract of the expand in 00026_order_shipment.sql (#945, story #803): requests, shipments and
-- shipment_lines are left with what docs/operations/transfers/shipments.md describes, once no code reads or
-- writes their old columns. A request is a wish and is never paid, so it loses payment_method and its old
-- statuses (done, not accepted); a shipment is the road of one completed order, which says to whom, the guest,
-- the delivery, the payment and the comment, so it loses those columns, its request and their checks, and
-- order_id becomes NOT NULL; a shipment line's price is its order line's.
--
-- Up fails and changes nothing while a shipment without an order exists, or a request done or not accepted:
-- the shipments flag is off, so production holds no such row. Down adds the dropped columns back, nullable,
-- and the old checks and index.

-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM shipments WHERE order_id IS NULL) THEN
        RAISE EXCEPTION 'a shipment without an order exists; the contract of shipments waits until none does';
    END IF;
END
$$;
-- +goose StatementEnd

-- Dropping payment_method drops the guest-only check that named it; it comes back without it.
ALTER TABLE requests
    DROP CONSTRAINT requests_not_accepted_guest_check,
    DROP CONSTRAINT requests_status_check,
    ADD CONSTRAINT requests_status_check CHECK (status IN ('new', 'accepted', 'declined', 'cancelled')),
    DROP COLUMN payment_method,
    ADD CONSTRAINT requests_guest_check CHECK (customer = 'guest' OR (guest_name IS NULL AND guest_phone IS NULL
        AND guest_address IS NULL AND delivery_price IS NULL));

-- The columns' checks go with them: the customer's, the guest-only ones and not accepted being a guest's.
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
    ALTER COLUMN order_id SET NOT NULL;

ALTER TABLE shipment_lines
    DROP COLUMN unit_price;

-- +goose Down
ALTER TABLE shipment_lines
    ADD COLUMN unit_price NUMERIC(10, 2);

ALTER TABLE shipments
    ALTER COLUMN order_id DROP NOT NULL,
    ADD COLUMN request_id UUID REFERENCES requests (id),
    ADD COLUMN customer VARCHAR(10) CHECK (customer IN ('point', 'guest')),
    ADD COLUMN customer_point_id UUID REFERENCES points (id),
    ADD COLUMN guest_name VARCHAR(100),
    ADD COLUMN guest_phone VARCHAR(30),
    ADD COLUMN guest_address VARCHAR(300),
    ADD COLUMN delivery_price NUMERIC(10, 2),
    ADD COLUMN payment_method VARCHAR(20) CHECK (payment_method IN ('cash', 'card', 'transfer')),
    ADD COLUMN comment VARCHAR(500),
    ADD CONSTRAINT shipments_check CHECK (customer = 'point' OR customer_point_id IS NULL),
    ADD CONSTRAINT shipments_check1 CHECK (customer = 'guest' OR (guest_name IS NULL AND guest_phone IS NULL
        AND guest_address IS NULL AND delivery_price IS NULL AND payment_method IS NULL)),
    ADD CONSTRAINT shipments_check2 CHECK (customer <> 'guest' OR status NOT IN ('on_the_way', 'received')
        OR payment_method IS NOT NULL),
    ADD CONSTRAINT shipments_not_accepted_guest_check CHECK (customer = 'guest' OR status <> 'not_accepted');
CREATE UNIQUE INDEX shipments_request_key ON shipments (request_id) WHERE status <> 'cancelled';

ALTER TABLE requests
    DROP CONSTRAINT requests_guest_check,
    DROP CONSTRAINT requests_status_check,
    ADD CONSTRAINT requests_status_check
        CHECK (status IN ('new', 'accepted', 'done', 'declined', 'cancelled', 'not_accepted')),
    ADD CONSTRAINT requests_not_accepted_guest_check CHECK (customer = 'guest' OR status <> 'not_accepted'),
    ADD COLUMN payment_method VARCHAR(20) CHECK (payment_method IN ('cash', 'card', 'transfer')),
    ADD CONSTRAINT requests_check2 CHECK (customer = 'guest' OR (guest_name IS NULL AND guest_phone IS NULL
        AND guest_address IS NULL AND delivery_price IS NULL AND payment_method IS NULL));
