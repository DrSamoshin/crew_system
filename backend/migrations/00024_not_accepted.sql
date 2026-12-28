-- A guest's request and a guest's shipment close as not_accepted (#910, story #803): a delivery the
-- guest did not take. Expand only: one more allowed status on each table and a CHECK that keeps it a
-- guest's; no data changes, and shipments_request_key stays as it is, so a not accepted shipment keeps
-- its closed request. Nothing writes the value until the backend uses it. Down drops the guest-only
-- CHECKs and restores both status CHECKs as 00023_shipments.sql made them; once a not_accepted row
-- exists the restored CHECK refuses it, and Down fails without losing anything. See
-- docs/operations/transfers/shipments.md, requests.md#statuses and shipment-and-receipt.md#statuses.

-- +goose Up
ALTER TABLE requests
    DROP CONSTRAINT requests_status_check,
    ADD CONSTRAINT requests_status_check
        CHECK (status IN ('new', 'accepted', 'done', 'declined', 'cancelled', 'not_accepted')),
    -- Not accepted is a guest's only.
    ADD CONSTRAINT requests_not_accepted_guest_check CHECK (customer = 'guest' OR status <> 'not_accepted');

ALTER TABLE shipments
    DROP CONSTRAINT shipments_status_check,
    ADD CONSTRAINT shipments_status_check
        CHECK (status IN ('ready', 'on_the_way', 'received', 'cancelled', 'not_accepted')),
    -- Not accepted is a guest's only.
    ADD CONSTRAINT shipments_not_accepted_guest_check CHECK (customer = 'guest' OR status <> 'not_accepted');

-- +goose Down
ALTER TABLE shipments
    DROP CONSTRAINT shipments_not_accepted_guest_check,
    DROP CONSTRAINT shipments_status_check,
    ADD CONSTRAINT shipments_status_check
        CHECK (status IN ('ready', 'on_the_way', 'received', 'cancelled'));

ALTER TABLE requests
    DROP CONSTRAINT requests_not_accepted_guest_check,
    DROP CONSTRAINT requests_status_check,
    ADD CONSTRAINT requests_status_check
        CHECK (status IN ('new', 'accepted', 'done', 'declined', 'cancelled'));
