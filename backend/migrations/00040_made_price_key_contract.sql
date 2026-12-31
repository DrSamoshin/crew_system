-- What goods from an own point really cost (#1316, story #1311), contract: a batch is told apart by made_price
-- too, so goods accepted at one internal price and made at different costs are two batches. The five-column
-- stock_balances_identity_key of 00037 is dropped; stock_balances_made_identity_key from 00039 stays. Runs once
-- the expand and its upsert on the six columns are deployed: no running code names the old key. Down recreates
-- it; it fails, losing nothing, once two batches differ only by made_price, which nothing writes while the
-- month_economics flag is off. See docs/operations/economics/point-economics.md#two-blocks-with-the-same-lines.

-- +goose Up
DROP INDEX stock_balances_identity_key;

-- +goose Down
CREATE UNIQUE INDEX stock_balances_identity_key ON stock_balances
    (point_id, product_id, unit_price, internal_price, is_internal) NULLS NOT DISTINCT;
