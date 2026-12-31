-- VAT: whether the organisation pays it, from the first day of a month until the next change, and the rate a cost
-- and an item of equipment were entered with (#1319, story #1318). Expand only: a new table and three nullable
-- columns, nothing existing changes, so the running version is unaffected. No data is migrated: what was entered
-- before has no rate and gets none. Nothing but NULL is written to the columns, and nothing to the table, before the
-- vat release turns its flag on, so Down, which drops them all, loses no data until then.
-- See docs/operations/economics/point-economics.md#vat.

-- +goose Up
-- The row in force in a month is the one with the latest starts_on not after its first day.
CREATE TABLE org_vat (
    id         UUID PRIMARY KEY,
    org_id     UUID NOT NULL REFERENCES organisations (id),
    -- The first day of a month.
    starts_on  DATE NOT NULL CHECK (EXTRACT(DAY FROM starts_on) = 1),
    pays       BOOLEAN NOT NULL,
    -- The rate offered for new sums, a percentage; 0 when VAT is not paid.
    rate       NUMERIC(5, 2) NOT NULL CHECK (rate >= 0 AND rate <= 100),
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    UNIQUE (org_id, starts_on)
);

-- The VAT within the sum, a percentage; 0 is no VAT, NULL a sum entered without a rate.
ALTER TABLE costs ADD COLUMN vat_rate NUMERIC(5, 2) CHECK (vat_rate >= 0 AND vat_rate <= 100);
ALTER TABLE equipment
    ADD COLUMN vat_rate      NUMERIC(5, 2) CHECK (vat_rate >= 0 AND vat_rate <= 100),
    ADD COLUMN sale_vat_rate NUMERIC(5, 2) CHECK (sale_vat_rate >= 0 AND sale_vat_rate <= 100);

-- +goose Down
ALTER TABLE equipment DROP COLUMN sale_vat_rate, DROP COLUMN vat_rate;
ALTER TABLE costs DROP COLUMN vat_rate;
DROP TABLE org_vat;
