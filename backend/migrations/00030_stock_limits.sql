-- The limits of a product at a point (#1014, story #1011): a minimum below which it is low and the figure
-- a restock brings it up to, both in the base unit. Expand only: a new table the running version does not
-- read; no limits is no row. That the product is an ingredient of the point's organisation is checked by
-- the API. Down drops the table: limits set while stock_limits was on are lost. See
-- docs/operations/supply/restocks.md#stock_limits.

-- +goose Up
CREATE TABLE stock_limits (
    id         UUID PRIMARY KEY,
    point_id   UUID NOT NULL REFERENCES points (id),
    product_id UUID NOT NULL REFERENCES products (id),
    -- Below it the product is low.
    minimum    NUMERIC(14, 4) NOT NULL CHECK (minimum > 0),
    up_to      NUMERIC(14, 4) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    UNIQUE (point_id, product_id),
    CHECK (up_to > minimum)
);

-- +goose Down
DROP TABLE stock_limits;
