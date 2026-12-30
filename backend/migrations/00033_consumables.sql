-- Consumables (#1103, story #1097): the third mark of a card, Consumable — a cup, a lid, a napkin that an
-- order uses up without being part of the product; what goes with a product for each type of order; and the
-- movement type consumable. Expand only: one column false on every existing card, which passes both CHECKs,
-- a new table the running version does not read, and one more type on the type CHECK; nothing writes them
-- while consumables is off. Down drops the table, restores both CHECKs and drops the column; once a
-- consumable card or a consumable movement exists the restored CHECKs refuse it and Down fails without
-- losing anything. See docs/operations/catalog/products.md, consumables.md and
-- docs/operations/stock/stock-movements.md.

-- +goose Up
ALTER TABLE products
    -- Consumable: has a balance, goes with orders by their type; never an ingredient or a product at once.
    ADD COLUMN is_consumable BOOLEAN NOT NULL DEFAULT false,
    -- The table CHECK (is_stored OR is_sold) of 00017_catalogue.sql.
    DROP CONSTRAINT products_check,
    ADD CONSTRAINT products_marks_check CHECK (is_stored OR is_sold OR is_consumable),
    ADD CONSTRAINT products_consumable_check CHECK (NOT (is_consumable AND (is_stored OR is_sold)));

-- What goes with a product, by the type of the order. That product_id is a product (is_sold) and
-- consumable_id a consumable of the same organisation is checked by the API.
CREATE TABLE product_consumables (
    id            UUID PRIMARY KEY,
    product_id    UUID NOT NULL REFERENCES products (id),
    order_type    VARCHAR(10) NOT NULL CHECK (order_type IN ('on_site', 'takeaway', 'delivery', 'to_stock')),
    consumable_id UUID NOT NULL REFERENCES products (id),
    -- In the consumable's base unit: for one piece of a product in pieces, for one order line otherwise.
    quantity      NUMERIC(14, 4) NOT NULL CHECK (quantity > 0),
    created_at    TIMESTAMPTZ NOT NULL,
    updated_at    TIMESTAMPTZ NOT NULL,
    UNIQUE (product_id, order_type, consumable_id)
);

ALTER TABLE stock_movements
    DROP CONSTRAINT stock_movements_type_check,
    ADD CONSTRAINT stock_movements_type_check
        CHECK (type IN ('supply', 'supply_cancelled', 'inventory', 'opening', 'made', 'used',
                        'transfer_in', 'transfer_out', 'sale', 'refund', 'converted_out', 'converted_in',
                        'consumable'));

-- +goose Down
DROP TABLE product_consumables;

ALTER TABLE stock_movements
    DROP CONSTRAINT stock_movements_type_check,
    ADD CONSTRAINT stock_movements_type_check
        CHECK (type IN ('supply', 'supply_cancelled', 'inventory', 'opening', 'made', 'used',
                        'transfer_in', 'transfer_out', 'sale', 'refund', 'converted_out', 'converted_in'));

ALTER TABLE products
    DROP CONSTRAINT products_consumable_check,
    DROP CONSTRAINT products_marks_check,
    ADD CONSTRAINT products_check CHECK (is_stored OR is_sold),
    DROP COLUMN is_consumable;
