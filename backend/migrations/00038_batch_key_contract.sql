-- Goods from own points (#1148, story #1101), contract: a batch is keyed by the five columns only, so goods
-- from an own point and the point's own goods at the same prices are two batches. The four-column key of
-- 00017 is dropped; stock_balances_identity_key from 00037 stays. Runs once the expand and its upsert on
-- the five columns are deployed: no running code names the old key. Down recreates the four-column key;
-- it fails, losing nothing, once two batches differ only by is_internal, which nothing
-- writes while the sales flag is off. See docs/operations/stock/stock-balances.md.

-- +goose Up
-- +goose StatementBegin
DO $$
DECLARE
    key text;
BEGIN
    SELECT c.conname INTO STRICT key
    FROM pg_constraint c
    WHERE c.conrelid = 'stock_balances'::regclass AND c.contype = 'u'
      AND (SELECT array_agg(a.attname::text ORDER BY k.ord)
           FROM unnest(c.conkey) WITH ORDINALITY AS k (attnum, ord)
           JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.attnum)
          = ARRAY['point_id', 'product_id', 'unit_price', 'internal_price'];
    EXECUTE format('ALTER TABLE stock_balances DROP CONSTRAINT %I', key);
END
$$;
-- +goose StatementEnd

-- +goose Down
ALTER TABLE stock_balances ADD UNIQUE NULLS NOT DISTINCT (point_id, product_id, unit_price, internal_price);
