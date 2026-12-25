-- name: EquipmentList :many
-- The organisation's equipment with where each item stands now (the open row of its places) and
-- that point's name; by name in any letter case.
SELECT e.id, e.name, e.bought_on, e.price, e.useful_life_months, e.out_of_use_on, e.sale_price,
       ep.point_id, p.name AS point_name
FROM equipment e
JOIN equipment_points ep ON ep.equipment_id = e.id AND ep.ends_on IS NULL
LEFT JOIN points p ON p.id = ep.point_id
WHERE e.org_id = @org_id
ORDER BY LOWER(e.name), e.id;

-- name: GetEquipment :one
-- An item of the organisation with where it stands now and that point's name.
SELECT e.id, e.name, e.bought_on, e.price, e.useful_life_months, e.out_of_use_on, e.sale_price,
       ep.point_id, p.name AS point_name
FROM equipment e
JOIN equipment_points ep ON ep.equipment_id = e.id AND ep.ends_on IS NULL
LEFT JOIN points p ON p.id = ep.point_id
WHERE e.org_id = @org_id AND e.id = @id;

-- name: EquipmentPlaces :many
-- Where an item of the organisation stood and stands, the latest first, with each point's name.
SELECT ep.point_id, p.name AS point_name, ep.starts_on, ep.ends_on
FROM equipment_points ep
JOIN equipment e ON e.id = ep.equipment_id AND e.org_id = @org_id
LEFT JOIN points p ON p.id = ep.point_id
WHERE ep.equipment_id = @equipment_id
ORDER BY ep.starts_on DESC;

-- name: EquipmentCosts :many
-- The costs that name an item, with their category's name; by date.
SELECT c.id, c.category_id, cc.name AS category_name, c.name, c.kind, c.period_months,
       c.amount::text AS amount, c.starts_on, c.ends_on
FROM costs c
JOIN cost_categories cc ON cc.id = c.category_id
WHERE c.org_id = @org_id AND c.equipment_id = @equipment_id
ORDER BY c.starts_on, LOWER(c.name), c.id;

-- name: InsertEquipment :one
INSERT INTO equipment (id, org_id, name, bought_on, price, useful_life_months, created_at, updated_at)
VALUES (gen_random_uuid(), @org_id, @name, @bought_on, @price::numeric, @useful_life_months, @now, @now)
RETURNING id;

-- name: InsertEquipmentPoint :one
INSERT INTO equipment_points (id, equipment_id, point_id, starts_on, created_at)
VALUES (gen_random_uuid(), @equipment_id, sqlc.narg(point_id), @starts_on, @now)
RETURNING id;

-- name: LockEquipment :one
-- An item of the organisation, held until the transaction ends, with its current place (the open
-- row of its places) and that point's name.
SELECT e.id, e.name, e.bought_on, e.price, e.useful_life_months, e.out_of_use_on, e.sale_price,
       ep.id AS place_id, ep.point_id, ep.starts_on AS place_starts_on, p.name AS point_name
FROM equipment e
JOIN equipment_points ep ON ep.equipment_id = e.id AND ep.ends_on IS NULL
LEFT JOIN points p ON p.id = ep.point_id
WHERE e.org_id = @org_id AND e.id = @id
FOR UPDATE OF e;

-- name: EndEquipmentPoint :exec
UPDATE equipment_points SET ends_on = @ends_on WHERE id = @id;

-- name: TakeEquipmentOutOfUse :exec
UPDATE equipment
SET out_of_use_on = @out_of_use_on, sale_price = sqlc.narg(sale_price)::numeric, updated_at = @now
WHERE id = @id;

-- name: EquipmentCostCount :one
-- How many costs name an item.
SELECT count(*) FROM costs WHERE equipment_id = @equipment_id;

-- name: EquipmentPlaceIDs :many
-- Where an item stood and stands, the earliest first.
SELECT id, point_id, starts_on, ends_on FROM equipment_points WHERE equipment_id = @equipment_id
ORDER BY starts_on;

-- name: DeleteEquipmentPoints :exec
DELETE FROM equipment_points WHERE equipment_id = @equipment_id;

-- name: DeleteEquipment :exec
DELETE FROM equipment WHERE id = @id;

-- name: LockEquipmentCost :one
-- A cost of the organisation that names the item, held until the transaction ends.
SELECT id, kind, starts_on, ends_on
FROM costs
WHERE org_id = @org_id AND equipment_id = @equipment_id AND id = @id
FOR UPDATE;

-- name: CorrectEquipment :exec
UPDATE equipment
SET name = @name, bought_on = @bought_on, price = @price::numeric, useful_life_months = @useful_life_months,
    out_of_use_on = sqlc.narg(out_of_use_on), sale_price = sqlc.narg(sale_price)::numeric, updated_at = @now
WHERE id = @id;

-- name: CorrectEquipmentPoint :exec
-- A place corrected in place: the item never stood where it was recorded.
UPDATE equipment_points
SET point_id = sqlc.narg(point_id), starts_on = @starts_on, ends_on = sqlc.narg(ends_on)
WHERE id = @id;

-- name: InsertEquipmentPlace :one
-- A place with its last day, null for the current place.
INSERT INTO equipment_points (id, equipment_id, point_id, starts_on, ends_on, created_at)
VALUES (gen_random_uuid(), @equipment_id, sqlc.narg(point_id), @starts_on, sqlc.narg(ends_on), @now)
RETURNING id;

-- name: DeleteEquipmentPoint :exec
DELETE FROM equipment_points WHERE id = @id;

-- name: EquipmentFirstCost :one
-- The first day of the earliest cost that names an item.
SELECT starts_on FROM costs WHERE equipment_id = @equipment_id ORDER BY starts_on LIMIT 1;
