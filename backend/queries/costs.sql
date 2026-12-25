-- name: CostCategories :many
-- The organisation's cost categories with how many costs each has: shown ones first, hidden ones
-- last, each group by name in any letter case.
SELECT c.id, c.name, c.is_active,
       (SELECT count(*) FROM costs WHERE costs.category_id = c.id)::bigint AS costs
FROM cost_categories c
WHERE c.org_id = $1
ORDER BY c.is_active DESC, LOWER(c.name), c.id;

-- name: LockOrganisationCostCategories :one
-- The organisation, locked until the transaction ends, so two categories cannot take one name at
-- once.
SELECT id FROM organisations WHERE id = $1 FOR UPDATE;

-- name: CostCategoryNameTaken :one
-- Whether another category of the organisation has the name, in any letter case.
SELECT EXISTS (
    SELECT 1 FROM cost_categories
    WHERE org_id = @org_id AND LOWER(name) = LOWER(@name)
      AND (sqlc.narg(except_id)::uuid IS NULL OR id <> sqlc.narg(except_id)::uuid)
);

-- name: InsertCostCategory :one
INSERT INTO cost_categories (id, org_id, name, is_active, created_at, updated_at)
VALUES (gen_random_uuid(), @org_id, @name, true, @now, @now)
RETURNING id;

-- name: LockCostCategory :one
-- The category of the organisation, locked until the transaction ends, with how many costs it has.
SELECT c.id, c.name, c.is_active,
       (SELECT count(*) FROM costs WHERE costs.category_id = c.id)::bigint AS costs
FROM cost_categories c
WHERE c.org_id = @org_id AND c.id = @id
FOR UPDATE OF c;

-- name: UpdateCostCategory :exec
UPDATE cost_categories SET name = @name, is_active = @is_active, updated_at = @now WHERE id = @id;

-- name: DeleteCostCategory :exec
DELETE FROM cost_categories WHERE id = $1;
