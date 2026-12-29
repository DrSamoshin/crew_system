-- Restock requests (#1022, story #1012): what a point asked for at once, its lines with how each was
-- decided, and on a supply the ordered line it received. Expand only: two new tables the running version
-- does not read, and one nullable column on stock_movements, null on every existing row; nothing writes
-- them while restocking is off. Down drops the column, then the tables: requests and lines made while the
-- flag was on are lost, the supplies themselves stay. See docs/operations/supply/restocks.md and
-- docs/operations/stock/stock-movements.md.

-- +goose Up
CREATE TABLE restocks (
    id         UUID PRIMARY KEY,
    -- The point that needs it.
    point_id   UUID NOT NULL REFERENCES points (id),
    comment    VARCHAR(500),
    created_by UUID NOT NULL REFERENCES users (id),
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE restock_lines (
    id               UUID PRIMARY KEY,
    restock_id       UUID NOT NULL REFERENCES restocks (id),
    -- An ingredient (is_stored), checked by the API.
    product_id       UUID NOT NULL REFERENCES products (id),
    -- What was asked, in the base unit.
    quantity         NUMERIC(14, 4) NOT NULL CHECK (quantity > 0),
    status           VARCHAR(12) NOT NULL
        CHECK (status IN ('waiting', 'requested', 'ordered', 'received', 'declined', 'withdrawn')),
    -- What was requested or ordered; null while waiting.
    decided_quantity NUMERIC(14, 4) CHECK (decided_quantity > 0),
    -- Set exactly when requested, and kept when received by it (checked by the API).
    request_id       UUID REFERENCES requests (id),
    -- Why it was declined, or why the request came back.
    reason           VARCHAR(300),
    decided_by       UUID REFERENCES users (id),
    decided_at       TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL,
    updated_at       TIMESTAMPTZ NOT NULL
);

ALTER TABLE stock_movements
    -- On a supply entered by receiving an ordered line.
    ADD COLUMN restock_line_id UUID REFERENCES restock_lines (id);

-- +goose Down
ALTER TABLE stock_movements
    DROP COLUMN restock_line_id;

DROP TABLE restock_lines;

DROP TABLE restocks;
