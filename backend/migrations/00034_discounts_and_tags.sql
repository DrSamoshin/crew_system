-- Discounts and tags (#1110, story #1099): the organisation's lists a till chooses from, the tags an order
-- carries, and on an order line the discount it was given. Expand only: three new tables the running
-- version does not read and one nullable column on order_lines, null on every existing line; nothing
-- writes them while discounts_and_tags is off. channel, condition and discount_rights wait for businesses
-- and loyalty programmes; the line's snapshots come with sales. Down drops the column, then the tables:
-- lists filled while the flag was on are lost. See docs/operations/discounts/discounts.md,
-- docs/operations/selling/tags.md and docs/operations/selling/orders.md.

-- +goose Up
CREATE TABLE discounts (
    id         UUID PRIMARY KEY,
    org_id     UUID NOT NULL REFERENCES organisations (id),
    -- What a member of staff sees.
    name       VARCHAR(100) NOT NULL,
    kind       VARCHAR(10) NOT NULL CHECK (kind IN ('percent', 'amount')),
    -- Per cent, or money.
    value      NUMERIC(10, 2) NOT NULL CHECK (value > 0),
    -- false is hidden.
    is_active  BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT discounts_percent_check CHECK (kind <> 'percent' OR value <= 100)
);

CREATE UNIQUE INDEX discounts_org_name_key ON discounts (org_id, LOWER(name));

CREATE TABLE tags (
    id         UUID PRIMARY KEY,
    org_id     UUID NOT NULL REFERENCES organisations (id),
    name       VARCHAR(50) NOT NULL,
    -- false is hidden.
    is_active  BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE UNIQUE INDEX tags_org_name_key ON tags (org_id, LOWER(name));

-- The tags an order carries; a row is deleted when the tag is taken off. That the tag is of the order's
-- organisation is checked by the API.
CREATE TABLE order_tags (
    order_id UUID NOT NULL REFERENCES orders (id),
    tag_id   UUID NOT NULL REFERENCES tags (id),
    UNIQUE (order_id, tag_id)
);

ALTER TABLE order_lines
    -- The discount the line was given: what makes a discount used.
    ADD COLUMN discount_id UUID REFERENCES discounts (id);

-- +goose Down
ALTER TABLE order_lines
    DROP COLUMN discount_id;

DROP TABLE order_tags;

DROP TABLE tags;

DROP TABLE discounts;
