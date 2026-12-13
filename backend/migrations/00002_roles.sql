-- Roles and their rights, and platform roles given to users (#74). The platform roles Base and
-- Administrator are seeded here. See docs/operations/access/memberships.md and
-- docs/operations/access/rights-and-roles.md.

-- +goose Up
CREATE TABLE roles (
    id                  UUID PRIMARY KEY,
    level               VARCHAR(16) NOT NULL
        CHECK (level IN ('platform', 'org', 'point', 'device')),
    -- Null exactly when the role is a platform role.
    org_id              UUID REFERENCES organisations (id),
    name                VARCHAR(100) NOT NULL,
    default_salary      NUMERIC(10, 2),
    default_hourly_rate NUMERIC(10, 2),
    is_owner            BOOLEAN NOT NULL DEFAULT false,
    archived_at         TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL,
    updated_at          TIMESTAMPTZ NOT NULL,
    CHECK ((level = 'platform') = (org_id IS NULL)),
    -- Pay only on org and point roles: the platform has no payroll and a device is not paid.
    CHECK (level IN ('org', 'point') OR (default_salary IS NULL AND default_hourly_rate IS NULL))
);

-- NULLS NOT DISTINCT, so two platform roles (org_id null) cannot share a name either.
CREATE UNIQUE INDEX roles_level_org_name_key
    ON roles (level, org_id, LOWER(name)) NULLS NOT DISTINCT;

-- The fixed Owner role, one per organisation.
CREATE UNIQUE INDEX roles_owner_key ON roles (org_id) WHERE is_owner;

-- A right is a constant in the code; there is no rights table.
CREATE TABLE role_rights (
    role_id UUID NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    "right" VARCHAR(64) NOT NULL,
    PRIMARY KEY (role_id, "right")
);

CREATE TABLE platform_assignments (
    user_id    UUID NOT NULL REFERENCES users (id),
    -- A platform role.
    role_id    UUID NOT NULL REFERENCES roles (id),
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (user_id, role_id)
);

-- The platform roles belong to the product. Base holds no right yet: what it opens is decided
-- with the shop. Administrator holds every right of the catalogue on every level: the list below
-- is the catalogue of the first feature (rights-and-roles.md), and a migration that adds a right to
-- the code's catalogue grants it to Administrator too.
INSERT INTO roles (id, level, org_id, name, created_at, updated_at) VALUES
    (gen_random_uuid(), 'platform', NULL, 'Base', now(), now()),
    (gen_random_uuid(), 'platform', NULL, 'Administrator', now(), now());

INSERT INTO role_rights (role_id, "right")
SELECT r.id, c."right"
FROM roles r
CROSS JOIN (VALUES
    ('platform.orgs.view'), ('platform.orgs.edit'),
    ('platform.admins.view'), ('platform.admins.edit'),
    ('platform.audit.view'),
    ('org.points.view'), ('org.points.edit'),
    ('org.settings.view'), ('org.settings.edit'),
    ('org.roles.view'), ('org.roles.edit'),
    ('org.staff.view'), ('org.staff.edit'),
    ('org.absences.view'), ('org.absences.edit'),
    ('org.events.view'), ('org.events.edit'),
    ('org.payroll.view'), ('org.payroll.edit'),
    ('point.staff.view'), ('point.staff.edit'),
    ('point.shifts.view'), ('point.shifts.edit'),
    ('point.payroll.view'), ('point.payroll.edit')
) AS c ("right")
WHERE r.level = 'platform' AND r.name = 'Administrator';

-- +goose Down
DROP TABLE platform_assignments;
DROP TABLE role_rights;
DROP TABLE roles;
