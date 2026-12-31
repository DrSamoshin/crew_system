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

-- name: CostsReachingMonth :many
-- The organisation's costs that reach the days from @first to @last: a one-off cost dated in them, a
-- recurring cost valid on any of them; with the category's name, the point's and the item's.
SELECT c.id, c.point_id, p.name AS point_name, c.equipment_id, e.name AS equipment_name, c.category_id,
       cc.name AS category_name, c.name, c.kind, c.period_months, c.amount::text AS amount,
       c.vat_rate, c.starts_on, c.ends_on
FROM costs c
JOIN cost_categories cc ON cc.id = c.category_id
LEFT JOIN points p ON p.id = c.point_id
LEFT JOIN equipment e ON e.id = c.equipment_id
WHERE c.org_id = @org_id
  AND c.starts_on <= @last
  AND (CASE WHEN c.kind = 'one_off' THEN c.starts_on >= @first
            ELSE c.ends_on IS NULL OR c.ends_on >= @first END)
ORDER BY c.starts_on, LOWER(c.name), c.id;

-- name: CategoryForCost :one
-- The category of the organisation a cost is entered in, and whether it is offered.
SELECT name, is_active FROM cost_categories WHERE org_id = @org_id AND id = @id FOR SHARE;

-- name: PointForCost :one
-- The point of the organisation a cost is entered on or read for; in a transaction it is held until
-- the transaction ends, so it is not closed meanwhile.
SELECT closes_on, name FROM points WHERE org_id = @org_id AND id = @id FOR SHARE;

-- name: InsertCost :one
INSERT INTO costs (id, org_id, point_id, equipment_id, category_id, name, kind, period_months, amount, vat_rate,
                   starts_on, ends_on, created_at, updated_at)
VALUES (gen_random_uuid(), @org_id, sqlc.narg(point_id), sqlc.narg(equipment_id), @category_id, @name, @kind,
        sqlc.narg(period_months), @amount::numeric, sqlc.narg(vat_rate)::numeric, @starts_on, sqlc.narg(ends_on),
        @now, @now)
RETURNING id;

-- name: LockCost :one
-- The cost of the organisation, locked until the transaction ends, with its category's name,
-- whether the category is offered, its point's name and its item's.
SELECT c.id, c.point_id, p.name AS point_name, c.equipment_id, e.name AS equipment_name, c.category_id,
       cc.name AS category_name, cc.is_active AS category_active, c.name, c.kind, c.period_months,
       c.amount::text AS amount, c.vat_rate, c.starts_on, c.ends_on
FROM costs c
JOIN cost_categories cc ON cc.id = c.category_id
LEFT JOIN points p ON p.id = c.point_id
LEFT JOIN equipment e ON e.id = c.equipment_id
WHERE c.org_id = @org_id AND c.id = @id
FOR UPDATE OF c;

-- name: GetCost :one
-- The cost of the organisation, with its category's name, its point's and its item's.
SELECT c.id, c.point_id, p.name AS point_name, c.equipment_id, e.name AS equipment_name, c.category_id,
       cc.name AS category_name, cc.is_active AS category_active, c.name, c.kind, c.period_months,
       c.amount::text AS amount, c.vat_rate, c.starts_on, c.ends_on
FROM costs c
JOIN cost_categories cc ON cc.id = c.category_id
LEFT JOIN points p ON p.id = c.point_id
LEFT JOIN equipment e ON e.id = c.equipment_id
WHERE c.org_id = @org_id AND c.id = @id;

-- name: EndCost :exec
UPDATE costs SET ends_on = sqlc.narg(ends_on), updated_at = @now WHERE id = @id;

-- name: CorrectCost :exec
UPDATE costs
SET point_id = sqlc.narg(point_id), equipment_id = sqlc.narg(equipment_id), category_id = @category_id,
    name = @name, kind = @kind,
    period_months = sqlc.narg(period_months), amount = @amount::numeric,
    vat_rate = sqlc.narg(vat_rate)::numeric, starts_on = @starts_on,
    ends_on = sqlc.narg(ends_on), updated_at = @now
WHERE id = @id;

-- name: DeleteCost :exec
DELETE FROM costs WHERE id = $1;

-- name: RecurringCostsFrom :many
-- The point's recurring costs that run on the day or after it: with no end, or ending on or after
-- it.
SELECT id, name FROM costs
WHERE org_id = @org_id AND point_id = @point_id AND kind = 'recurring'
  AND (ends_on IS NULL OR ends_on >= @day)
ORDER BY starts_on, LOWER(name), id;

-- name: ItemForCost :one
-- The item of the organisation a cost names: its name and the day it was bought. In a transaction it
-- is held until the transaction ends, so it is not corrected meanwhile.
SELECT name, bought_on FROM equipment WHERE org_id = @org_id AND id = @id FOR SHARE;

-- name: ItemPlacesForCost :many
-- Where an item stood and stands, the earliest first, with each point's name and closing date.
SELECT ep.point_id, p.name AS point_name, p.closes_on, ep.starts_on, ep.ends_on
FROM equipment_points ep
LEFT JOIN points p ON p.id = ep.point_id
WHERE ep.equipment_id = @equipment_id
ORDER BY ep.starts_on;

-- name: OrgItemPlaces :many
-- Where each item of the organisation stood and stands, by item and the earliest first, with each
-- point's name.
SELECT ep.equipment_id, ep.point_id, p.name AS point_name, ep.starts_on, ep.ends_on
FROM equipment_points ep
JOIN equipment e ON e.id = ep.equipment_id
LEFT JOIN points p ON p.id = ep.point_id
WHERE e.org_id = @org_id
ORDER BY ep.equipment_id, ep.starts_on;

-- name: PointsByCreation :many
-- The organisation's points, first created first.
SELECT id FROM points WHERE org_id = @org_id ORDER BY created_at, id;

-- name: CostPoints :many
-- The organisation's points with their closing dates, closed ones included; by name in any letter
-- case.
SELECT id, name, closes_on FROM points WHERE org_id = @org_id ORDER BY LOWER(name), id;
