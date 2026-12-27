-- A point's order types (#793, story #791): on site, takeaway and to stock replace the four
-- capability columns, which nothing read or wrote. Expand and contract in one migration: the three
-- columns are added false for every existing point, so a point made before this makes nothing, and
-- the four are dropped. Nothing reads the new columns while orders_to_stock is off, so Down loses only
-- order types set after the release. See docs/operations/points/points.md#order-types-are-columns-not-a-table
-- and docs/operations/points/capabilities.md.

-- +goose Up
ALTER TABLE points
    -- Serves guests here.
    ADD COLUMN orders_on_site  BOOLEAN NOT NULL DEFAULT false,
    -- Sells to guests to take away.
    ADD COLUMN orders_takeaway BOOLEAN NOT NULL DEFAULT false,
    -- Makes goods into its stock.
    ADD COLUMN orders_to_stock BOOLEAN NOT NULL DEFAULT false,
    DROP COLUMN sells_to_guests,
    DROP COLUMN sells_to_businesses,
    DROP COLUMN ships_to_points,
    DROP COLUMN produces;

-- +goose Down
ALTER TABLE points
    ADD COLUMN sells_to_guests     BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN sells_to_businesses BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN ships_to_points     BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN produces            BOOLEAN NOT NULL DEFAULT false,
    DROP COLUMN orders_on_site,
    DROP COLUMN orders_takeaway,
    DROP COLUMN orders_to_stock;
