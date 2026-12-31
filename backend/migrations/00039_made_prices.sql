-- What goods from an own point really cost (#1313, story #1311), expand: stock_balances.made_price, a part of a
-- batch's identity, with a six-column unique index beside stock_balances_identity_key, and
-- stock_movements.made_amount. Both are null on every existing row: goods received before have one price. The
-- batch upsert names the six columns; while nothing writes made_price the same rows match, so the running
-- version, which upserts on the five, is unaffected. Dropping stock_balances_identity_key is the contract step,
-- #1316. Down loses nothing while the month_economics flag is off, as nothing writes either column until then.
-- See docs/operations/economics/point-economics.md#two-blocks-with-the-same-lines.

-- +goose Up
-- What a base unit really cost the point that made it; only of goods from an own point.
ALTER TABLE stock_balances ADD COLUMN made_price NUMERIC(14, 6);
CREATE UNIQUE INDEX stock_balances_made_identity_key ON stock_balances
    (point_id, product_id, unit_price, internal_price, is_internal, made_price) NULLS NOT DISTINCT;
-- What the quantity really cost, with its sign, of a movement of goods from an own point; null where not known.
ALTER TABLE stock_movements ADD COLUMN made_amount NUMERIC(14, 4);

-- +goose Down
ALTER TABLE stock_movements DROP COLUMN made_amount;
DROP INDEX stock_balances_made_identity_key;
ALTER TABLE stock_balances DROP COLUMN made_price;
