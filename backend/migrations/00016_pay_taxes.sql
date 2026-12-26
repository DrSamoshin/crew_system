-- The organisation's lists of taxes on pay, each in force from the first day of a month until the
-- next, and the taxes of each list (#739, story #737). Expand only: two new tables, nothing existing
-- changes, so the running version is unaffected. No data is migrated: an organisation has no list
-- until its owner enters one, and a month with no list in force looks as today. Nothing reads or
-- writes the lists before the pay_taxes release turns its flag on, so Down loses nothing until then.
-- See docs/operations/staff/pay-taxes.md#tables.

-- +goose Up
-- The list in force in a month is the one with the latest starts_on not after its first day.
CREATE TABLE pay_tax_lists (
    id         UUID PRIMARY KEY,
    org_id     UUID NOT NULL REFERENCES organisations (id),
    -- The first day of a month; a month is never divided between two lists.
    starts_on  DATE NOT NULL CHECK (EXTRACT(DAY FROM starts_on) = 1),
    created_by UUID REFERENCES users (id),
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    UNIQUE (org_id, starts_on)
);

-- One tax of a list. That the withheld rates of a list add up to less than 100 spans rows and is
-- checked by the API.
CREATE TABLE pay_tax_rates (
    id       UUID PRIMARY KEY,
    list_id  UUID NOT NULL REFERENCES pay_tax_lists (id),
    -- As entered, never translated.
    name     VARCHAR(100) NOT NULL,
    -- withheld: the employee's part; on_top: the organisation's.
    kind     VARCHAR(10) NOT NULL CHECK (kind IN ('withheld', 'on_top')),
    percent  NUMERIC(5, 2) NOT NULL CHECK (percent > 0 AND percent <= 100),
    -- The order they were entered in, kept on every screen.
    position SMALLINT NOT NULL
);

-- A name stands once on each side of a list, whatever its case.
CREATE UNIQUE INDEX pay_tax_rates_list_kind_name_key ON pay_tax_rates (list_id, kind, LOWER(name));

-- +goose Down
DROP TABLE pay_tax_rates;
DROP TABLE pay_tax_lists;
