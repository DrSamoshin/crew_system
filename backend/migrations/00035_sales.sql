-- Sales to guests (#1115, story #1101): what a guest's order, its refund and a paid request keep, and the
-- sales rights given to the roles that hold every right — the platform's Administrator and every Owner.
-- Expand only: nullable columns, null on every existing row but paid_on of a completed guest's order, which
-- takes completed_on, the day its income stood on until now; nothing else writes them while sales is off.
-- A role that already holds a right keeps its row. The contract — a guest's order always paid and never
-- cancelled, and no status assembled — is a task of its own after the release.
-- Down drops the columns and removes the rights rows Up gives; the backfill is lost harmlessly.
-- See docs/operations/selling/orders.md, docs/operations/transfers/shipments.md#requests and
-- docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.

-- +goose Up
ALTER TABLE orders
    -- The point's day the guest paid: the day of the income. Set with payment_method.
    ADD COLUMN paid_on DATE;

UPDATE orders SET paid_on = completed_on WHERE customer = 'guest' AND status = 'completed';

ALTER TABLE order_lines
    -- A guest's only: snapshots of the product, its category and the discount taken, when written.
    ADD COLUMN name            VARCHAR(100),
    ADD COLUMN category_name   VARCHAR(100),
    ADD COLUMN discount_name   VARCHAR(100),
    -- The money taken off.
    ADD COLUMN discount_amount NUMERIC(10, 2),
    -- Only on a refund row, optional; the same on every row written together.
    ADD COLUMN refund_reason   VARCHAR(300);

ALTER TABLE requests
    -- Of a guest, when paid before it was accepted; null otherwise.
    ADD COLUMN payment_method VARCHAR(20) CHECK (payment_method IN ('cash', 'card', 'transfer')),
    -- Set with payment_method: the asked point's day.
    ADD COLUMN paid_on        DATE,
    ADD CONSTRAINT requests_paid_check CHECK ((payment_method IS NULL) = (paid_on IS NULL)),
    ADD CONSTRAINT requests_paid_guest_check CHECK (customer = 'guest' OR payment_method IS NULL);

INSERT INTO role_rights (id, role_id, "right")
SELECT gen_random_uuid(), r.id, c."right"
FROM roles r
CROSS JOIN (VALUES ('point.sales.view'), ('point.sales.edit')) AS c ("right")
WHERE ((r.level = 'platform' AND r.name = 'Administrator') OR r.is_owner)
  AND NOT EXISTS (
      SELECT 1 FROM role_rights rr WHERE rr.role_id = r.id AND rr."right" = c."right"
  );

-- +goose Down
-- The rights are removed from Administrator and every Owner, as Up gives them, also where one held them
-- before Up; any other role an organisation gave them keeps them.
DELETE FROM role_rights
WHERE "right" IN ('point.sales.view', 'point.sales.edit')
  AND role_id IN (
      SELECT id FROM roles WHERE (level = 'platform' AND name = 'Administrator') OR is_owner
  );

ALTER TABLE requests
    DROP CONSTRAINT requests_paid_guest_check,
    DROP CONSTRAINT requests_paid_check,
    DROP COLUMN paid_on,
    DROP COLUMN payment_method;

ALTER TABLE order_lines
    DROP COLUMN refund_reason,
    DROP COLUMN discount_amount,
    DROP COLUMN discount_name,
    DROP COLUMN category_name,
    DROP COLUMN name;

ALTER TABLE orders
    DROP COLUMN paid_on;
