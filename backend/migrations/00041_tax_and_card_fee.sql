-- The organisation's tax and its card fee, each in force from the first day of a month until the next change
-- (#1315, story #1311). Expand only: two new tables, nothing existing changes, so the running version is
-- unaffected. No data is migrated: an organisation has neither until its owner enters one. Nothing reads or writes
-- them before the month_economics release turns its flag on, so Down, which drops both, loses nothing until then.
-- org_card_fees replaces the former design of acquiring_rates, which was never built.
-- See docs/operations/economics/point-economics.md#taxes and #the-card-fee.

-- +goose Up
-- The row in force in a month is the one with the latest starts_on not after its first day.
CREATE TABLE org_taxes (
    id         UUID PRIMARY KEY,
    org_id     UUID NOT NULL REFERENCES organisations (id),
    -- The first day of a month.
    starts_on  DATE NOT NULL CHECK (EXTRACT(DAY FROM starts_on) = 1),
    -- What the rate is taken of: the revenue less refunds, or the organisation's profit in the month.
    base       VARCHAR(10) NOT NULL CHECK (base IN ('revenue', 'profit')),
    -- A percentage; 0 stops the tax from its month.
    rate       NUMERIC(5, 2) NOT NULL CHECK (rate >= 0 AND rate <= 100),
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    UNIQUE (org_id, starts_on)
);

CREATE TABLE org_card_fees (
    id         UUID PRIMARY KEY,
    org_id     UUID NOT NULL REFERENCES organisations (id),
    -- The first day of a month.
    starts_on  DATE NOT NULL CHECK (EXTRACT(DAY FROM starts_on) = 1),
    -- A percentage of what guests paid by card; 0 stops the fee from its month.
    rate       NUMERIC(5, 2) NOT NULL CHECK (rate >= 0 AND rate <= 100),
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    UNIQUE (org_id, starts_on)
);

-- +goose Down
DROP TABLE org_card_fees;
DROP TABLE org_taxes;
