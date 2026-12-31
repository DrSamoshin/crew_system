-- The VAT in what is in stock (#1322, story #1318), contract: a batch is told apart by unit_vat and made_vat too, so two
-- supplies at one price with different rates are two batches. The six-column stock_balances_made_identity_key of 00039
-- is dropped; stock_balances_vat_identity_key from 00044 stays. Runs once the expand and its upsert on the eight columns
-- are deployed: no running code names the old key. Down recreates it; it fails, losing nothing, once two batches differ
-- only by their VAT, which nothing writes while the vat flag is off. See docs/operations/economics/point-economics.md#vat.

-- +goose Up
DROP INDEX stock_balances_made_identity_key;

-- +goose Down
CREATE UNIQUE INDEX stock_balances_made_identity_key ON stock_balances
    (point_id, product_id, unit_price, internal_price, is_internal, made_price) NULLS NOT DISTINCT;
