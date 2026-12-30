-- Goods from own points (#1147, story #1101), expand: stock_balances.is_internal, part of a batch's
-- identity, with a five-column unique index beside the four-column key, and stock_movements.internal_amount.
-- Existing batches stay the point's own (false) and existing movements took nothing internal (0). The batch
-- upsert names the five columns; while nothing writes true the same rows match, so the running version is
-- unaffected. Dropping the four-column key is the contract step, #1148. Down loses nothing while the sales
-- flag is off, as nothing writes true or a non-zero internal_amount until then. See
-- docs/operations/stock/stock-balances.md and docs/operations/stock/stock-movements.md.

-- +goose Up
ALTER TABLE stock_balances ADD COLUMN is_internal BOOLEAN NOT NULL DEFAULT false;
CREATE UNIQUE INDEX stock_balances_identity_key ON stock_balances
    (point_id, product_id, unit_price, internal_price, is_internal) NULLS NOT DISTINCT;
ALTER TABLE stock_movements ADD COLUMN internal_amount NUMERIC(14, 4) NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE stock_movements DROP COLUMN internal_amount;
DROP INDEX stock_balances_identity_key;
ALTER TABLE stock_balances DROP COLUMN is_internal;
