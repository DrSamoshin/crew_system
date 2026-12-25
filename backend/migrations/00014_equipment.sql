-- The equipment an organisation bought, where each item stood and when, and the column by which a
-- cost names the item it is for (#588, story #586). Expand only: existing costs keep equipment_id
-- null and satisfy the new check, so the running version is unaffected. Nothing writes equipment or
-- a cost naming an item before the equipment release turns its flag on, so Down loses nothing until
-- then. See docs/operations/economics/costs-tables.md.

-- +goose Up
CREATE TABLE equipment (
    id                 UUID PRIMARY KEY,
    org_id             UUID NOT NULL REFERENCES organisations (id),
    name               VARCHAR(100) NOT NULL,
    -- The write-off starts here.
    bought_on          DATE NOT NULL,
    price              NUMERIC(12, 2) NOT NULL,
    useful_life_months SMALLINT NOT NULL CHECK (useful_life_months > 0),
    -- Null while in use.
    out_of_use_on      DATE,
    -- Null unless sold.
    sale_price         NUMERIC(12, 2),
    created_at         TIMESTAMPTZ NOT NULL,
    updated_at         TIMESTAMPTZ NOT NULL,
    CHECK (out_of_use_on IS NULL OR out_of_use_on >= bought_on),
    CHECK (sale_price IS NULL OR out_of_use_on IS NOT NULL)
);

-- Where an item stood, and when.
CREATE TABLE equipment_points (
    id           UUID PRIMARY KEY,
    equipment_id UUID NOT NULL REFERENCES equipment (id),
    -- Null means shared.
    point_id     UUID REFERENCES points (id),
    -- The first is bought_on.
    starts_on    DATE NOT NULL,
    -- Null for the current place.
    ends_on      DATE,
    created_at   TIMESTAMPTZ NOT NULL
);

-- The item a cost is for; the point is then where the item stands, so a cost names one or the
-- other.
ALTER TABLE costs
    ADD COLUMN equipment_id UUID REFERENCES equipment (id),
    ADD CHECK (point_id IS NULL OR equipment_id IS NULL);

-- +goose Down
ALTER TABLE costs DROP COLUMN equipment_id;

DROP TABLE equipment_points;
DROP TABLE equipment;
