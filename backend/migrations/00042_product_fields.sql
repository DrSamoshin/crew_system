-- The fields a category gives its products (#1332, story #1331): the organisation's fields, which of them a
-- category has and in what order, the values to choose from, and the values of a product. Expand only: four
-- new tables the running version does not read; nothing existing changes and no data is migrated. Nothing
-- writes them while category_fields is off, so Down, which drops the four, loses nothing until then. See
-- docs/operations/catalog/product-fields.md#tables.

-- +goose Up
CREATE TABLE product_fields (
    id         UUID PRIMARY KEY,
    org_id     UUID NOT NULL REFERENCES organisations (id),
    -- As entered, never translated.
    name       VARCHAR(100) NOT NULL,
    -- One value, several values or a number; never changes.
    kind       VARCHAR(10) NOT NULL CHECK (kind IN ('one', 'many', 'number')),
    -- Of a number only; null — left empty. Never changes.
    unit       VARCHAR(20),
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    CHECK (unit IS NULL OR kind = 'number')
);

CREATE UNIQUE INDEX product_fields_org_name_key ON product_fields (org_id, LOWER(name));

-- Which fields a category has. That both are of the same organisation is checked by the API.
CREATE TABLE category_fields (
    id          UUID PRIMARY KEY,
    category_id UUID NOT NULL REFERENCES product_categories (id),
    field_id    UUID NOT NULL REFERENCES product_fields (id),
    -- The order on a product and among the filters; gaps are allowed.
    position    INTEGER NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL,
    UNIQUE (category_id, field_id)
);

-- The values to choose from, of a field that is not a number, which is checked by the API.
CREATE TABLE product_field_options (
    id         UUID PRIMARY KEY,
    field_id   UUID NOT NULL REFERENCES product_fields (id),
    -- As entered, never translated.
    name       VARCHAR(100) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE UNIQUE INDEX product_field_options_field_name_key ON product_field_options (field_id, LOWER(name));

-- The values of a product: one row for a field of one value and for a number, several for a field of several
-- values. That the option is of the field, and one row for a field of one value, are checked by the API.
CREATE TABLE product_field_values (
    id         UUID PRIMARY KEY,
    product_id UUID NOT NULL REFERENCES products (id),
    field_id   UUID NOT NULL REFERENCES product_fields (id),
    option_id  UUID REFERENCES product_field_options (id),
    number     NUMERIC(14, 4) CHECK (number >= 0),
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    CHECK (num_nonnulls(option_id, number) = 1),
    -- A value once for a product, and one number of a field: its option_id is null.
    UNIQUE NULLS NOT DISTINCT (product_id, field_id, option_id)
);

-- +goose Down
DROP TABLE product_field_values;
DROP TABLE product_field_options;
DROP TABLE category_fields;
DROP TABLE product_fields;
