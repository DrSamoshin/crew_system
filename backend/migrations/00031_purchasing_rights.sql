-- The purchasing rights (#1014, story #1011) given to the roles that hold every right: the platform's
-- Administrator and every organisation's Owner. No table changes: only role_rights rows are added, so the
-- running version is unaffected. A role that already holds a right keeps its row. See
-- docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.

-- +goose Up
INSERT INTO role_rights (id, role_id, "right")
SELECT gen_random_uuid(), r.id, c."right"
FROM roles r
CROSS JOIN (VALUES ('point.purchasing.view'), ('point.purchasing.edit')) AS c ("right")
WHERE ((r.level = 'platform' AND r.name = 'Administrator') OR r.is_owner)
  AND NOT EXISTS (
      SELECT 1 FROM role_rights rr WHERE rr.role_id = r.id AND rr."right" = c."right"
  );

-- +goose Down
-- Only the rows Up gives are removed, from Administrator and every Owner: a role an organisation gave
-- these rights itself keeps them.
DELETE FROM role_rights
WHERE "right" IN ('point.purchasing.view', 'point.purchasing.edit')
  AND role_id IN (
      SELECT id FROM roles WHERE (level = 'platform' AND name = 'Administrator') OR is_owner
  );
