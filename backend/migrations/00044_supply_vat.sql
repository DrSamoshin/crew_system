-- The VAT in what is in stock (#1320, story #1318), expand: stock_balances.unit_vat and made_vat, parts of a batch's
-- identity, with an eight-column unique index beside stock_balances_made_identity_key; stock_movements.vat_amount and
-- made_vat_amount, and vat_rate, the rate a supply was entered with. A price and what the goods really cost each have a
-- VAT of their own, as they are two figures: between own points the internal price has none, while the VAT in the real
-- cost stays known for the organisation. No data is migrated: what is there has no VAT. The batch upsert names the eight
-- columns; while nothing writes a VAT the same rows match, so the running version, which upserts on the six, is
-- unaffected. Dropping stock_balances_made_identity_key is the contract step, #1322; until then two batches cannot differ
-- only by their VAT. Down loses nothing while the vat flag is off, as nothing writes the columns until then. See
-- docs/operations/economics/point-economics.md#vat.

-- +goose Up
ALTER TABLE stock_balances
    -- The VAT in unit_price; none in the price of goods from an own point.
    ADD COLUMN unit_vat NUMERIC(14, 6) NOT NULL DEFAULT 0,
    -- The VAT in made_price; 0 without one.
    ADD COLUMN made_vat NUMERIC(14, 6) NOT NULL DEFAULT 0;
CREATE UNIQUE INDEX stock_balances_vat_identity_key ON stock_balances
    (point_id, product_id, unit_price, internal_price, is_internal, made_price, unit_vat, made_vat) NULLS NOT DISTINCT;
ALTER TABLE stock_movements
    -- The VAT in amount, with its sign.
    ADD COLUMN vat_amount      NUMERIC(14, 4) NOT NULL DEFAULT 0,
    -- The VAT in made_amount, with its sign; 0 where made_amount is null.
    ADD COLUMN made_vat_amount NUMERIC(14, 4) NOT NULL DEFAULT 0,
    -- The rate entered with a supply, a percentage; 0 is no VAT, NULL a supply entered without a rate.
    ADD COLUMN vat_rate        NUMERIC(5, 2) CHECK (vat_rate >= 0 AND vat_rate <= 100);

-- +goose Down
ALTER TABLE stock_movements DROP COLUMN vat_rate, DROP COLUMN made_vat_amount, DROP COLUMN vat_amount;
DROP INDEX stock_balances_vat_identity_key;
ALTER TABLE stock_balances DROP COLUMN made_vat, DROP COLUMN unit_vat;
