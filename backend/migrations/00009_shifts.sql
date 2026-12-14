-- A point's working day and the employees in it (#131). See docs/operations/staff/shifts.md.
-- btree_gist, which the EXCLUDE below needs for uuid equality, comes with 00003.

-- +goose Up
-- One shift per point per day: two managers assigning at once produce one row, not two. Created
-- with its first assignment and deleted with its last; starts_at and ends_at follow them.
CREATE TABLE shifts (
    id         UUID PRIMARY KEY,
    point_id   UUID NOT NULL REFERENCES points (id),
    -- The point's business day.
    date       DATE NOT NULL,
    -- Earliest assignment start.
    starts_at  TIMESTAMPTZ NOT NULL,
    -- Latest assignment end.
    ends_at    TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    UNIQUE (point_id, date)
);

-- An employee working a shift under a role. The plan is the fact unless corrected: null actual
-- times read as the planned ones.
CREATE TABLE shift_assignments (
    id           UUID PRIMARY KEY,
    shift_id     UUID NOT NULL REFERENCES shifts (id),
    employee_id  UUID NOT NULL REFERENCES employees (id),
    -- The role worked under; its rate is the one in force on the shift's date.
    role_id      UUID NOT NULL REFERENCES roles (id),
    planned_from TIMESTAMPTZ NOT NULL,
    planned_to   TIMESTAMPTZ NOT NULL,
    actual_from  TIMESTAMPTZ,
    actual_to    TIMESTAMPTZ,
    -- scheduled, or missed: the employee did not come.
    status       VARCHAR(10) NOT NULL DEFAULT 'scheduled' CHECK (status IN ('scheduled', 'missed')),
    -- Came late through their own fault.
    late         BOOLEAN NOT NULL DEFAULT false,
    -- Left early through their own fault.
    left_early   BOOLEAN NOT NULL DEFAULT false,
    created_by   UUID NOT NULL REFERENCES users (id),
    created_at   TIMESTAMPTZ NOT NULL,
    updated_at   TIMESTAMPTZ NOT NULL,
    CHECK (planned_to > planned_from),
    CHECK (actual_from IS NULL OR actual_to IS NULL OR actual_to > actual_from),
    -- missed: no actual times, no marks, zero hours; the plan stays.
    CHECK (status <> 'missed' OR (actual_from IS NULL AND actual_to IS NULL AND NOT late AND NOT left_early)),
    -- Nobody is in two places at once: at any point, around midnight included, on planned times,
    -- missed ones counted.
    EXCLUDE USING gist (employee_id WITH =, tstzrange(planned_from, planned_to) WITH &&)
);

-- +goose Down
DROP TABLE shift_assignments;
DROP TABLE shifts;
