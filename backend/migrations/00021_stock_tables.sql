-- Stock movements and counts (#777, story #775): stock_movements, every change to a balance, and
-- inventories with their lines, a count of a point's stock. stock_balances exists since #765.
-- stock_movements.order_id and .shipment_id are not created here: they come with the tables they
-- reference, in the stories of orders to stock and of shipments, which also add their movement types.
-- Expand only: three new tables, nothing existing changes, so the running version is unaffected. No
-- data is migrated. Nothing reads or writes these tables while the stock flag is off, so Down loses
-- nothing until then. See docs/operations/stock/stock-movements.md and inventories.md.

-- +goose Up
-- A count of a point's stock.
CREATE TABLE inventories (
    id          UUID PRIMARY KEY,
    point_id    UUID NOT NULL REFERENCES points (id),
    -- Null — the whole stock.
    category_id UUID REFERENCES product_categories (id),
    -- The point's day the count is for; not later than its today, checked by the API.
    counted_on  DATE NOT NULL,
    created_by  UUID NOT NULL REFERENCES users (id),
    applied_by  UUID REFERENCES users (id),
    -- Null while it is open.
    applied_at  TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL
);

-- One open count per point.
CREATE UNIQUE INDEX inventories_open_point_key ON inventories (point_id) WHERE applied_at IS NULL;

-- What was found of one product. That the product is an ingredient is checked by the API.
CREATE TABLE inventory_lines (
    id           UUID PRIMARY KEY,
    inventory_id UUID NOT NULL REFERENCES inventories (id),
    product_id   UUID NOT NULL REFERENCES products (id),
    -- What was found, in the base unit.
    counted      NUMERIC(14, 4) NOT NULL CHECK (counted >= 0),
    -- When the quantity was entered or last changed.
    counted_at   TIMESTAMPTZ NOT NULL,
    -- The balance less what was on the way, written when the count is applied.
    expected     NUMERIC(14, 4),
    -- Entered only for a product with no price at the point.
    unit_price   NUMERIC(14, 6),
    created_at   TIMESTAMPTZ NOT NULL,
    updated_at   TIMESTAMPTZ NOT NULL,
    UNIQUE (inventory_id, product_id)
);

-- Every change to a balance, append-only: a mistake is another movement, never an edit.
CREATE TABLE stock_movements (
    id           UUID PRIMARY KEY,
    point_id     UUID NOT NULL REFERENCES points (id),
    product_id   UUID NOT NULL REFERENCES products (id),
    -- The types of this story; orders to stock and shipments add theirs.
    type         VARCHAR(20) NOT NULL CHECK (type IN ('supply', 'supply_cancelled', 'inventory', 'opening')),
    -- Signed: positive in, negative out.
    quantity     NUMERIC(14, 4) NOT NULL,
    -- What the quantity cost, with the same sign.
    amount       NUMERIC(14, 4) NOT NULL,
    -- Null when a device did it.
    user_id      UUID REFERENCES users (id),
    inventory_id UUID REFERENCES inventories (id),
    -- The movement it cancels: of a supply or of an order to stock.
    cancels_id   UUID UNIQUE REFERENCES stock_movements (id),
    -- The point's business day, resolved when the movement is written.
    occurred_on  DATE NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE inventory_lines;
DROP TABLE stock_movements;
DROP TABLE inventories;
