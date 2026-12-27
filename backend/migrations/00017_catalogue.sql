-- The organisation's catalogue — categories, one card for everything it handles, a card's recipe
-- and its prices at each point — and stock_balances, from which a card reads what is on hand and the
-- last price (#765, story #763). Expand only: five new tables, nothing existing changes, so the
-- running version is unaffected. No data is migrated: a new organisation has no categories and no
-- cards. stock_balances stays empty until the stock story writes to it. Nothing reads or writes these
-- tables before the catalogue release turns its flag on, so Down loses nothing until then. See
-- docs/operations/catalog/products.md, product-categories.md, recipe-lines.md,
-- product-point-prices.md and docs/operations/stock/stock-balances.md.

-- +goose Up
-- A flat list per organisation, used as a filter.
CREATE TABLE product_categories (
    id         UUID PRIMARY KEY,
    org_id     UUID NOT NULL REFERENCES organisations (id),
    -- As entered, never translated.
    name       VARCHAR(100) NOT NULL,
    -- false is hidden: not offered, kept on its cards.
    is_active  BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE UNIQUE INDEX product_categories_org_name_key ON product_categories (org_id, LOWER(name));

-- Everything a business handles. That the category is of the same organisation is checked by the
-- API.
CREATE TABLE products (
    id             UUID PRIMARY KEY,
    org_id         UUID NOT NULL REFERENCES organisations (id),
    category_id    UUID NOT NULL REFERENCES product_categories (id),
    name           VARCHAR(100) NOT NULL,
    -- g, ml or pcs: constants the code owns, validated on write.
    base_unit      VARCHAR(8) NOT NULL,
    -- Ingredient: has a balance, may be an input or shipped.
    is_stored      BOOLEAN NOT NULL DEFAULT false,
    -- Product: may have an external price and be sold.
    is_sold        BOOLEAN NOT NULL DEFAULT false,
    -- How much the recipe makes, in the base unit; null without a recipe. Set exactly when the card
    -- has recipe lines, which spans rows and is kept by the API.
    recipe_yield   NUMERIC(14, 4) CHECK (recipe_yield > 0),
    -- Minutes from start to end for the whole recipe_yield; null — not said.
    recipe_minutes NUMERIC(8, 2) CHECK (recipe_minutes >= 0),
    -- false is hidden: a card once used is hidden, never deleted.
    is_active      BOOLEAN NOT NULL DEFAULT true,
    created_at     TIMESTAMPTZ NOT NULL,
    updated_at     TIMESTAMPTZ NOT NULL,
    CHECK (is_stored OR is_sold)
);

CREATE UNIQUE INDEX products_org_name_key ON products (org_id, LOWER(name));

-- What a product is made of; there is no recipes table. That the input is an ingredient and that no
-- cycle runs through several recipes are checked by the API.
CREATE TABLE recipe_lines (
    id               UUID PRIMARY KEY,
    -- The output.
    product_id       UUID NOT NULL REFERENCES products (id),
    input_product_id UUID NOT NULL REFERENCES products (id),
    -- In the input's base unit, for the whole recipe_yield of the output.
    quantity         NUMERIC(14, 4) NOT NULL CHECK (quantity > 0),
    created_at       TIMESTAMPTZ NOT NULL,
    updated_at       TIMESTAMPTZ NOT NULL,
    UNIQUE (product_id, input_product_id),
    CHECK (product_id <> input_product_id)
);

-- A product's external and internal price at a point. A change is a new row from the day it is
-- made; the price in force on a day is the row with the latest starts_on not after it. That the
-- point is of the product's organisation and the marks a kind needs are checked by the API.
CREATE TABLE product_point_prices (
    id         UUID PRIMARY KEY,
    product_id UUID NOT NULL REFERENCES products (id),
    point_id   UUID NOT NULL REFERENCES points (id),
    kind       VARCHAR(10) NOT NULL CHECK (kind IN ('external', 'internal')),
    -- Per kilogram, litre or piece; null — no price from this day.
    price      NUMERIC(10, 2) CHECK (price >= 0),
    starts_on  DATE NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    UNIQUE (product_id, point_id, kind, starts_on)
);

-- A batch: what is at a point, of one product, at one price. That the product is an ingredient is
-- checked by the API. No CHECK on quantity: a negative balance is a working state.
CREATE TABLE stock_balances (
    id             UUID PRIMARY KEY,
    point_id       UUID NOT NULL REFERENCES points (id),
    product_id     UUID NOT NULL REFERENCES products (id),
    -- What a base unit cost: the price of a gram, so six decimals.
    unit_price     NUMERIC(14, 6) NOT NULL,
    -- Per base unit; only for goods made at this point that has one.
    internal_price NUMERIC(14, 6),
    -- In the product's base unit. May be negative.
    quantity       NUMERIC(14, 4) NOT NULL,
    -- When goods last came into it; the latest one holds the last price.
    last_in_at     TIMESTAMPTZ NOT NULL,
    -- The FIFO order.
    created_at     TIMESTAMPTZ NOT NULL,
    updated_at     TIMESTAMPTZ NOT NULL,
    -- A supply at an existing price tops that row up.
    UNIQUE NULLS NOT DISTINCT (point_id, product_id, unit_price, internal_price)
);

-- +goose Down
DROP TABLE stock_balances;
DROP TABLE product_point_prices;
DROP TABLE recipe_lines;
DROP TABLE products;
DROP TABLE product_categories;
