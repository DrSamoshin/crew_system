-- name: ListPoints :many
-- Every point of the organisation, by name.
SELECT id, name, timezone, address, opens_on, closes_on
FROM points WHERE org_id = $1 ORDER BY LOWER(name), id;

-- name: EmployeePoints :many
-- The points of the organisation where the employee holds a point role valid on the day, by name.
SELECT p.id, p.name, p.timezone, p.address, p.opens_on, p.closes_on
FROM points p
WHERE p.org_id = @org_id
  AND p.id IN (
    SELECT erp.point_id
    FROM employee_role_points erp
    JOIN employee_roles er ON er.id = erp.employee_role_id
    WHERE er.employee_id = @employee_id
      AND er.starts_on <= @day
      AND (er.ends_on IS NULL OR er.ends_on >= @day)
  )
ORDER BY LOWER(p.name), p.id;

-- name: PointHoursOf :many
-- Every hours row of the points, the latest first for each point.
SELECT point_id, hours, starts_on FROM point_hours
WHERE point_id = ANY(@point_ids::uuid[])
ORDER BY point_id, starts_on DESC;

-- name: PointNameTaken :one
-- Whether another point of the organisation has the name, whatever its case.
SELECT EXISTS (
  SELECT 1 FROM points WHERE org_id = @org_id AND LOWER(name) = LOWER(@name::text)
);

-- name: InsertPoint :one
INSERT INTO points (id, org_id, name, timezone, address, opens_on, created_at, updated_at)
VALUES (gen_random_uuid(), @org_id, @name, @timezone, @address, @opens_on, @now, @now)
RETURNING id;

-- name: InsertPointHours :one
INSERT INTO point_hours (id, point_id, hours, starts_on, created_by, created_at, updated_at)
VALUES (gen_random_uuid(), @point_id, @hours, @starts_on, @created_by, @now, @now)
RETURNING id;

-- name: LockPoint :one
-- The point of the organisation, locked until the transaction ends, so changes to it run one at
-- a time.
SELECT id, name, timezone, address, opens_on, closes_on
FROM points WHERE org_id = @org_id AND id = @id FOR UPDATE;

-- name: GetPoint :one
SELECT id, name, timezone, address, opens_on, closes_on
FROM points WHERE org_id = @org_id AND id = @id;

-- name: OtherPointNameTaken :one
-- Whether a point of the organisation other than this one has the name, whatever its case.
SELECT EXISTS (
  SELECT 1 FROM points
  WHERE org_id = @org_id AND id <> @id AND LOWER(name) = LOWER(@name::text)
);

-- name: UpdatePoint :exec
UPDATE points
SET name = @name, address = @address, timezone = @timezone, opens_on = @opens_on, updated_at = @now
WHERE id = @id;

-- name: ClosePoint :exec
UPDATE points SET closes_on = @closes_on, updated_at = @now WHERE id = @id;

-- name: PointHoursHistory :many
-- Every hours row of the point, the latest first.
SELECT id, hours, starts_on FROM point_hours WHERE point_id = $1 ORDER BY starts_on DESC;

-- name: ReplacePointHours :exec
UPDATE point_hours SET hours = @hours, updated_at = @now WHERE id = @id;

-- name: MovePointHours :exec
UPDATE point_hours SET starts_on = @starts_on, updated_at = @now WHERE id = @id;

-- name: DeletePointHours :exec
DELETE FROM point_hours WHERE id = $1;

-- name: PointOrderTypes :many
-- The order types of the points (#795): on site, takeaway, to stock, and shipment (#937), read only with
-- the shipments feature. See docs/operations/points/capabilities.md.
SELECT id, orders_on_site, orders_takeaway, orders_to_stock, orders_shipment
FROM points WHERE id = ANY(@ids::uuid[]);

-- name: SetPointOrderTypes :exec
UPDATE points
SET orders_on_site = @orders_on_site, orders_takeaway = @orders_takeaway, orders_to_stock = @orders_to_stock,
    updated_at = @now
WHERE id = @id;

-- name: SetPointShipment :exec
-- The order type Shipment of a point (#937), written only with the shipments feature.
UPDATE points SET orders_shipment = @orders_shipment, updated_at = @now WHERE id = @id;

-- name: OpenOrderOfType :one
-- The first order of the type at the point not yet completed or cancelled: in the way of turning the
-- type off.
SELECT id, number, occurred_on
FROM orders
WHERE point_id = @point_id AND type = @type AND status IN ('open', 'assembled')
ORDER BY occurred_on, number
LIMIT 1;

-- name: BalancesAtPoint :many
-- The products whose balance at the point is not zero, by name: they refuse closing it (#785).
SELECT p.id, p.name
FROM stock_balances b
JOIN products p ON p.id = b.product_id
WHERE b.point_id = @point_id
GROUP BY p.id, p.name
HAVING sum(b.quantity) <> 0
ORDER BY p.name, p.id;

-- name: OpenOrdersOfPoint :many
-- The orders of the point, or to ship to it (#940), not yet completed or cancelled, by day and number: they refuse
-- closing it (#799).
SELECT id, type, number, occurred_on
FROM orders
WHERE (point_id = $1 OR customer_point_id = $1) AND status IN ('open', 'assembled')
ORDER BY occurred_on, number;

-- name: OpenTransfersOfPoint :many
-- The requests of the point, asked of it or by it, and its shipments, out or in, that are ready or on the way, with
-- the other side — a point or a guest — and the day a request is needed: they refuse closing it (#812). A request
-- refuses while it is new, or accepted while its live order — not cancelled — has not got as far as a received, not
-- accepted or cancelled shipment (#940). A shipment of an order reads whom it goes to from the order. Requests
-- first, by day; then shipments, oldest first.
SELECT 'request'::text AS kind, r.id, r.status,
       COALESCE(CASE WHEN r.point_id = @point_id THEN COALESCE(cp.name, r.guest_name) ELSE ap.name END, '')::text
           AS other,
       r.needed_on, r.created_at
FROM requests r
JOIN points ap ON ap.id = r.point_id
LEFT JOIN points cp ON cp.id = r.customer_point_id
WHERE (r.point_id = @point_id OR r.customer_point_id = @point_id)
  AND (r.status = 'new'
       OR r.status = 'accepted' AND EXISTS (
           SELECT 1 FROM orders o
           WHERE o.request_id = r.id AND o.status <> 'cancelled'
             AND NOT EXISTS (SELECT 1 FROM shipments es WHERE es.order_id = o.id
                             AND es.status IN ('received', 'not_accepted', 'cancelled'))))
UNION ALL
SELECT 'shipment'::text, s.id, s.status,
       COALESCE(CASE WHEN s.point_id = @point_id THEN COALESCE(cp.name, s.guest_name, o.guest_name) ELSE sp.name END,
                '')::text,
       NULL::date, s.created_at
FROM shipments s
JOIN points sp ON sp.id = s.point_id
LEFT JOIN orders o ON o.id = s.order_id
LEFT JOIN points cp ON cp.id = COALESCE(s.customer_point_id, o.customer_point_id)
WHERE (s.point_id = @point_id OR COALESCE(s.customer_point_id, o.customer_point_id) = @point_id)
  AND s.status IN ('ready', 'on_the_way')
ORDER BY 1, 5, 6, 2;
