-- The tables an organisation's people and their roles live in, and the invitation that creates
-- an organisation (#83). See docs/operations/organisation/organisations.md#vacation_norms,
-- docs/operations/access/employees.md and docs/operations/access/memberships.md.

-- +goose Up
-- The EXCLUDE on employee_roles compares UUIDs with = inside a GiST index.
CREATE EXTENSION IF NOT EXISTS btree_gist;

-- Vacation days per year, from when: the norm in force on a day is the row with the latest
-- starts_on not after it.
CREATE TABLE vacation_norms (
    id            UUID PRIMARY KEY,
    org_id        UUID NOT NULL REFERENCES organisations (id),
    days_per_year SMALLINT NOT NULL CHECK (days_per_year >= 0),
    starts_on     DATE NOT NULL,
    -- Null for the row written with the organisation.
    created_by    UUID REFERENCES users (id),
    created_at    TIMESTAMPTZ NOT NULL,
    updated_at    TIMESTAMPTZ NOT NULL,
    UNIQUE (org_id, starts_on)
);

-- Somebody working for one organisation, with a user or without. Never deleted.
CREATE TABLE employees (
    id           UUID PRIMARY KEY,
    org_id       UUID NOT NULL REFERENCES organisations (id),
    -- Null until somebody accepts an invitation; nulls are not unique.
    user_id      UUID REFERENCES users (id),
    display_name VARCHAR(100) NOT NULL,
    -- Null for the founder of the organisation.
    created_by   UUID REFERENCES users (id),
    created_at   TIMESTAMPTZ NOT NULL,
    updated_at   TIMESTAMPTZ NOT NULL,
    UNIQUE (org_id, user_id)
);

-- An employee holding a role of their organisation, with their own pay, for a period. A change
-- is a new row; the same role twice in overlapping periods is refused.
CREATE TABLE employee_roles (
    id          UUID PRIMARY KEY,
    employee_id UUID NOT NULL REFERENCES employees (id),
    role_id     UUID NOT NULL REFERENCES roles (id),
    -- Per month. Null when this role is not salaried.
    salary      NUMERIC(10, 2) CHECK (salary >= 0),
    -- Per hour. Null when the employee is not put on shifts under it.
    hourly_rate NUMERIC(10, 2) CHECK (hourly_rate >= 0),
    starts_on   DATE NOT NULL,
    -- Null while it continues.
    ends_on     DATE,
    -- Null for the founder's Owner role.
    created_by  UUID REFERENCES users (id),
    created_at  TIMESTAMPTZ NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL,
    CHECK (ends_on IS NULL OR ends_on >= starts_on),
    EXCLUDE USING gist (
        employee_id WITH =, role_id WITH =,
        daterange(starts_on, COALESCE(ends_on, 'infinity'), '[]') WITH &&
    )
);

-- The points a point role is held at. point_id gets its reference to points when the points
-- migration creates that table.
CREATE TABLE employee_role_points (
    id               UUID PRIMARY KEY,
    employee_role_id UUID NOT NULL REFERENCES employee_roles (id),
    point_id         UUID NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL,
    UNIQUE (employee_role_id, point_id)
);

-- The weekly days and hours of a salary.
CREATE TABLE employee_role_schedules (
    id               UUID PRIMARY KEY,
    employee_role_id UUID NOT NULL REFERENCES employee_roles (id),
    -- 1 Monday to 7 Sunday.
    weekday          SMALLINT NOT NULL CHECK (weekday BETWEEN 1 AND 7),
    starts_at        TIME NOT NULL,
    -- Earlier than starts_at means past midnight.
    ends_at          TIME NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL,
    UNIQUE (employee_role_id, weekday)
);

-- A link or code that creates an organisation. Single use, revocable; the row stays.
CREATE TABLE registration_invitations (
    id         UUID PRIMARY KEY,
    -- Also what the link carries.
    code       VARCHAR(32) NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    -- The organisation it created, once used.
    org_id     UUID REFERENCES organisations (id),
    -- A user holding platform.orgs.edit.
    created_by UUID NOT NULL REFERENCES users (id),
    created_at TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE registration_invitations;
DROP TABLE employee_role_schedules;
DROP TABLE employee_role_points;
DROP TABLE employee_roles;
DROP TABLE employees;
DROP TABLE vacation_norms;
-- Created with these tables, so dropped with them.
DROP EXTENSION IF EXISTS btree_gist;
