-- Points and their weekly opening hours with a period (#102); employee_role_points.point_id gets
-- its reference to points. See docs/operations/points/points.md and
-- docs/operations/access/memberships.md#employee_role_points.

-- +goose Up
-- A place where selling happens. Never deleted, only closed.
CREATE TABLE points (
    id                  UUID PRIMARY KEY,
    org_id              UUID NOT NULL REFERENCES organisations (id),
    name                VARCHAR(100) NOT NULL,
    -- IANA, e.g. Europe/Vilnius.
    timezone            VARCHAR(64) NOT NULL,
    -- One line, as it is written on the sign.
    address             TEXT,
    latitude            NUMERIC(9, 6),
    longitude           NUMERIC(9, 6),
    sells_to_guests     BOOLEAN NOT NULL DEFAULT false,
    sells_to_businesses BOOLEAN NOT NULL DEFAULT false,
    ships_to_points     BOOLEAN NOT NULL DEFAULT false,
    -- Runs recipes as a document.
    produces            BOOLEAN NOT NULL DEFAULT false,
    -- The first day the point works; may lie in the future.
    opens_on            DATE NOT NULL,
    -- The first day it no longer works; null while it works.
    closes_on           DATE,
    created_at          TIMESTAMPTZ NOT NULL,
    updated_at          TIMESTAMPTZ NOT NULL,
    CHECK (closes_on IS NULL OR closes_on > opens_on)
);

CREATE UNIQUE INDEX points_org_name_key ON points (org_id, LOWER(name));

-- The weekly opening hours of a point, from when: the hours in force on a day are the row with
-- the latest starts_on not after it.
CREATE TABLE point_hours (
    id         UUID PRIMARY KEY,
    point_id   UUID NOT NULL REFERENCES points (id),
    -- {"monday": {"open": "08:00", "close": "20:00"}, ...}
    hours      JSONB NOT NULL,
    starts_on  DATE NOT NULL,
    created_by UUID REFERENCES users (id),
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    UNIQUE (point_id, starts_on)
);

-- No point role is held anywhere before points exist: no released code writes
-- employee_role_points yet, so no row stands in the way.
ALTER TABLE employee_role_points
    ADD CONSTRAINT employee_role_points_point_id_fkey FOREIGN KEY (point_id) REFERENCES points (id);

-- +goose Down
ALTER TABLE employee_role_points DROP CONSTRAINT employee_role_points_point_id_fkey;
DROP TABLE point_hours;
DROP TABLE points;
