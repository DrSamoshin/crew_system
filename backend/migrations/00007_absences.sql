-- An employee's absences: paid and unpaid vacation and sick leave (#151). See
-- docs/operations/staff/absences.md.

-- +goose Up
-- The EXCLUDE below uses btree_gist, created by 00003_org_people.sql.
CREATE TABLE absences (
    id                UUID PRIMARY KEY,
    employee_id       UUID NOT NULL REFERENCES employees (id),
    kind              VARCHAR(20) NOT NULL
        CHECK (kind IN ('paid_vacation', 'unpaid_vacation', 'sick_leave')),
    starts_on         DATE NOT NULL,
    -- Inclusive.
    ends_on           DATE NOT NULL,
    -- The system's suggestion. Paid vacation only.
    calculated_amount NUMERIC(10, 2),
    -- What is paid. Starts as the suggestion; null only for a sick leave still waiting for its
    -- amount.
    amount            NUMERIC(10, 2),
    created_by        UUID NOT NULL REFERENCES users (id),
    created_at        TIMESTAMPTZ NOT NULL,
    updated_at        TIMESTAMPTZ NOT NULL,
    CHECK (ends_on >= starts_on),
    CHECK (amount >= 0),
    CHECK (kind = 'paid_vacation' OR calculated_amount IS NULL),
    CHECK (kind <> 'unpaid_vacation' OR amount = 0),
    CHECK (kind = 'sick_leave' OR amount IS NOT NULL),
    -- Absences of one employee do not overlap.
    EXCLUDE USING gist (
        employee_id WITH =,
        daterange(starts_on, ends_on, '[]') WITH &&
    )
);

-- +goose Down
DROP TABLE absences;
