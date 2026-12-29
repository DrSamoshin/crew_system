-- What is inside one piece of a card (#988, story #985): 1000 g, 330 ml. Expand only: two nullable
-- columns, null on every existing card ("not said"), set together, the quantity above zero and the
-- unit g or ml. That they are said only on a card in pcs is kept by the API. Nothing reads or writes
-- them while pack_contents is off. Down drops both columns, losing only contents set after the
-- release. See docs/operations/catalog/products.md and units.md#what-is-inside-a-pack.

-- +goose Up
ALTER TABLE products
    ADD COLUMN content_quantity NUMERIC(14, 4) CHECK (content_quantity > 0),
    ADD COLUMN content_unit VARCHAR(8) CHECK (content_unit IN ('g', 'ml')),
    ADD CONSTRAINT products_content_check CHECK ((content_quantity IS NULL) = (content_unit IS NULL));

-- +goose Down
ALTER TABLE products
    DROP CONSTRAINT products_content_check,
    DROP COLUMN content_unit,
    DROP COLUMN content_quantity;
