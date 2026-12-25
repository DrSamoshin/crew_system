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
