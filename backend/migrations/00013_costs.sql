-- Costs of a point or of the organisation, and their categories (#575, story #573), and the four
-- costs rights given to the roles that hold every right: the platform's Administrator and every
-- organisation's Owner. Expand only: nothing existing changes. costs.equipment_id is not created
-- here; it comes with the equipment table in the equipment story. Nothing writes a cost before the
-- costs release turns its flag on, so Down loses nothing until then. See
-- docs/operations/economics/costs-tables.md and
-- docs/operations/access/rights-and-roles.md#features-of-the-first-release.

-- +goose Up
CREATE TABLE cost_categories (
    id         UUID PRIMARY KEY,
    org_id     UUID NOT NULL REFERENCES organisations (id),
    name       VARCHAR(100) NOT NULL,
    -- false is hidden: not offered, kept on its costs.
    is_active  BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE UNIQUE INDEX cost_categories_org_name_key ON cost_categories (org_id, LOWER(name));

CREATE TABLE costs (
    id            UUID PRIMARY KEY,
    org_id        UUID NOT NULL REFERENCES organisations (id),
    -- Null means the organisation carries it.
    point_id      UUID REFERENCES points (id),
    category_id   UUID NOT NULL REFERENCES cost_categories (id),
    name          VARCHAR(100) NOT NULL,
    kind          VARCHAR(10) NOT NULL CHECK (kind IN ('one_off', 'recurring')),
    -- recurring only.
    period_months SMALLINT,
    -- Once, or per period, as billed.
    amount        NUMERIC(12, 2) NOT NULL,
    -- The date, or the first day.
    starts_on     DATE NOT NULL,
    -- recurring only; null while it continues.
    ends_on       DATE,
    created_at    TIMESTAMPTZ NOT NULL,
    updated_at    TIMESTAMPTZ NOT NULL,
    CHECK (kind = 'recurring' OR (ends_on IS NULL AND period_months IS NULL)),
    -- A recurring cost always has a period.
    CHECK (kind = 'one_off' OR (period_months IS NOT NULL AND period_months IN (1, 3, 6, 12))),
    CHECK (ends_on IS NULL OR ends_on >= starts_on)
);

-- A role that already holds a right keeps its row: an organisation registered after the costs
-- rights joined the catalogue (#576) has an Owner holding them.
INSERT INTO role_rights (id, role_id, "right")
SELECT gen_random_uuid(), r.id, c."right"
FROM roles r
CROSS JOIN (VALUES
    ('org.costs.view'), ('org.costs.edit'),
    ('point.costs.view'), ('point.costs.edit')
) AS c ("right")
WHERE ((r.level = 'platform' AND r.name = 'Administrator') OR r.is_owner)
  AND NOT EXISTS (
      SELECT 1 FROM role_rights rr WHERE rr.role_id = r.id AND rr."right" = c."right"
  );

-- +goose Down
-- The costs rights are removed from every role, not only from Administrator and Owner: without
-- the tables the feature does not exist, so no role may keep a right to it.
DELETE FROM role_rights
WHERE "right" IN ('org.costs.view', 'org.costs.edit', 'point.costs.view', 'point.costs.edit');

DROP TABLE costs;
DROP TABLE cost_categories;
