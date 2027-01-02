-- A card is deleted for good, and its emptied category with it (#1392): a card that the history holds keeps its row,
-- marked by deleted_at, and may be left without a category; its name is free for a new card. A count of a deleted
-- category keeps the category's name. Expand only: two empty columns and looser constraints, so the running version
-- works on the new schema; no data is changed. That version does not know deleted_at: rolled back to, it lists deleted
-- cards again until the fix goes forward.
--
-- Down restores the former constraints and drops the columns. Once a card was deleted or a counted category was, it
-- fails before it changes anything: the former schema has no place for either. See docs/operations/catalog/products.md
-- and docs/operations/stock/inventories.md#inventories.

-- +goose Up
ALTER TABLE products
    -- Null while the card exists.
    ADD COLUMN deleted_at TIMESTAMPTZ,
    -- Null only on a deleted card whose category was deleted after it.
    ALTER COLUMN category_id DROP NOT NULL,
    ADD CONSTRAINT products_category_check CHECK (category_id IS NOT NULL OR deleted_at IS NOT NULL);

DROP INDEX products_org_name_key;
CREATE UNIQUE INDEX products_org_name_key ON products (org_id, LOWER(name)) WHERE deleted_at IS NULL;

ALTER TABLE inventories
    -- The name the category had when it was deleted; null while it exists and for the whole stock.
    ADD COLUMN category_name VARCHAR(100),
    ADD CONSTRAINT inventories_category_check CHECK (category_id IS NULL OR category_name IS NULL),
    ADD CONSTRAINT inventories_open_category_check CHECK (applied_at IS NOT NULL OR category_name IS NULL);

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM products WHERE deleted_at IS NOT NULL) THEN
        RAISE EXCEPTION 'a deleted card exists; the former schema would bring it back';
    END IF;
    IF EXISTS (SELECT 1 FROM inventories WHERE category_name IS NOT NULL) THEN
        RAISE EXCEPTION 'a count of a deleted category exists; the former schema would lose its name';
    END IF;
END
$$;
-- +goose StatementEnd

ALTER TABLE inventories
    DROP CONSTRAINT inventories_open_category_check,
    DROP CONSTRAINT inventories_category_check,
    DROP COLUMN category_name;

DROP INDEX products_org_name_key;
CREATE UNIQUE INDEX products_org_name_key ON products (org_id, LOWER(name));

ALTER TABLE products
    DROP CONSTRAINT products_category_check,
    ALTER COLUMN category_id SET NOT NULL,
    DROP COLUMN deleted_at;
