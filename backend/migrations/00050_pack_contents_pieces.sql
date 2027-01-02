-- What is inside one piece of a card may be said in pieces too (#1402): a box of tea holds 20 tea bags.
-- Only the check of products.content_unit is loosened: every existing row passes it, no data is changed,
-- and the running version, which writes g and ml alone, works with it. Down restores the former check;
-- once a card says pieces the check refuses it, and Down fails without losing anything. See
-- docs/operations/catalog/products.md and units.md#what-is-inside-a-pack.

-- +goose Up
-- products_content_unit_check is the name PostgreSQL gave the unnamed check of 00028_pack_contents.sql.
ALTER TABLE products
    DROP CONSTRAINT products_content_unit_check,
    ADD CONSTRAINT products_content_unit_check CHECK (content_unit IN ('g', 'ml', 'pcs'));

-- +goose Down
ALTER TABLE products
    DROP CONSTRAINT products_content_unit_check,
    ADD CONSTRAINT products_content_unit_check CHECK (content_unit IN ('g', 'ml'));
