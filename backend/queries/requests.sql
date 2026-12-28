-- Requests between points (#806, story #803). See docs/operations/transfers/requests.md and shipments.md.

-- name: InsertRequest :one
-- A point's request to another point, new.
INSERT INTO requests (id, point_id, customer, customer_point_id, needed_on, comment, status, created_by, created_at,
                      updated_at)
VALUES (gen_random_uuid(), @point_id, 'point', @customer_point_id, @needed_on, sqlc.narg(comment), 'new', @created_by,
        @now, @now)
RETURNING id;

-- name: InsertGuestRequest :one
-- A guest's request written down at the asked point, new; paid when the way it was paid is given (#807).
INSERT INTO requests (id, point_id, customer, guest_name, guest_phone, guest_address, delivery_price, payment_method,
                      needed_on, comment, status, created_by, created_at, updated_at)
VALUES (gen_random_uuid(), @point_id, 'guest', @guest_name, @guest_phone, @guest_address, @delivery_price::numeric,
        sqlc.narg(payment_method), @needed_on, sqlc.narg(comment), 'new', @created_by, @now, @now)
RETURNING id;

-- name: InsertRequestLine :one
-- A line; a guest's carries the external price when it was added.
INSERT INTO request_lines (id, request_id, product_id, quantity, unit_price, created_at, updated_at)
VALUES (gen_random_uuid(), @request_id, @product_id, @quantity::numeric, sqlc.narg(unit_price)::numeric, @now, @now)
RETURNING id;

-- name: DeleteRequestLines :exec
DELETE FROM request_lines WHERE request_id = $1;

-- name: LockRequest :one
-- A request of the organisation, locked until the transaction ends, with whether it has an open shipment. Whatever
-- makes a shipment of it locks it the same way, so a decline and a shipment never cross.
SELECT r.id, r.point_id, r.customer, r.customer_point_id, r.needed_on, COALESCE(r.comment, '')::text AS comment,
       r.status, COALESCE(r.decline_reason, '')::text AS decline_reason,
       COALESCE(r.guest_name, '')::text AS guest_name, COALESCE(r.guest_phone, '')::text AS guest_phone,
       COALESCE(r.guest_address, '')::text AS guest_address, COALESCE(r.delivery_price::text, '')::text AS delivery_price,
       COALESCE(r.payment_method, '')::text AS payment_method,
       EXISTS (SELECT 1 FROM shipments s WHERE s.request_id = r.id AND s.status IN ('ready', 'on_the_way'))::boolean
           AS has_open_shipment
FROM requests r
JOIN points p ON p.id = r.point_id
WHERE r.id = @id AND p.org_id = @org_id
FOR UPDATE OF r;

-- name: UpdateRequest :exec
UPDATE requests SET needed_on = @needed_on, comment = sqlc.narg(comment), updated_at = @now WHERE id = @id;

-- name: UpdateGuestRequest :exec
UPDATE requests
SET guest_name = @guest_name, guest_phone = @guest_phone, guest_address = @guest_address,
    delivery_price = @delivery_price::numeric, needed_on = @needed_on, comment = sqlc.narg(comment), updated_at = @now
WHERE id = @id;

-- name: SetRequestPayment :exec
UPDATE requests SET payment_method = @payment_method, updated_at = @now WHERE id = @id;

-- name: SetRequestStatus :exec
UPDATE requests SET status = @status, decline_reason = sqlc.narg(decline_reason), updated_at = @now WHERE id = @id;

-- name: PointRequests :many
-- The requests asked of a point and those it asked, with the names of both points: open ones first by the day
-- they are needed, then — when asked for — done, declined and cancelled ones, the latest day first; only one when
-- its id is given.
SELECT r.id, r.point_id, ap.name AS point_name, r.customer, r.customer_point_id,
       COALESCE(cp.name, '')::text AS customer_point_name, COALESCE(r.guest_name, '')::text AS guest_name,
       COALESCE(r.guest_phone, '')::text AS guest_phone, COALESCE(r.guest_address, '')::text AS guest_address,
       COALESCE(r.delivery_price::text, '')::text AS delivery_price, COALESCE(r.payment_method, '')::text AS payment_method,
       (r.payment_method IS NOT NULL)::boolean AS paid, r.needed_on, COALESCE(r.comment, '')::text AS comment,
       r.status, COALESCE(r.decline_reason, '')::text AS decline_reason, r.created_at,
       EXISTS (SELECT 1 FROM shipments s WHERE s.request_id = r.id AND s.status IN ('ready', 'on_the_way'))::boolean
           AS has_open_shipment
FROM requests r
JOIN points ap ON ap.id = r.point_id
LEFT JOIN points cp ON cp.id = r.customer_point_id
WHERE (r.point_id = @point_id OR r.customer_point_id = @point_id)
  AND (@closed::boolean OR r.status IN ('new', 'accepted'))
  AND (sqlc.narg(id)::uuid IS NULL OR r.id = sqlc.narg(id)::uuid)
ORDER BY (r.status IN ('new', 'accepted')) DESC,
         CASE WHEN r.status IN ('new', 'accepted') THEN r.needed_on END ASC,
         CASE WHEN r.status NOT IN ('new', 'accepted') THEN r.needed_on END DESC,
         r.created_at, r.id;

-- name: RequestLines :many
-- What requests ask for, with each product's name and unit, by name.
SELECT l.id, l.request_id, l.product_id, p.name, p.base_unit, l.quantity::text AS quantity,
       COALESCE(l.unit_price::text, '')::text AS unit_price
FROM request_lines l
JOIN products p ON p.id = l.product_id
WHERE l.request_id = ANY(@ids::uuid[])
ORDER BY l.request_id, p.name, l.id;

-- name: GuestProducts :many
-- The shown products of the organisation kept in stock with an external price in force at the point on the day,
-- not empty, by name: what a guest is offered (#807).
SELECT p.id, p.name, p.base_unit, x.price::text AS price
FROM products p
JOIN LATERAL (
    SELECT pp.price FROM product_point_prices pp
    WHERE pp.product_id = p.id AND pp.point_id = @point_id AND pp.kind = 'external' AND pp.starts_on <= @day
    ORDER BY pp.starts_on DESC LIMIT 1
) x ON x.price IS NOT NULL
WHERE p.org_id = @org_id AND p.is_stored AND p.is_active
ORDER BY LOWER(p.name), p.id;
-- name: RequestHasOpenShipment :one
-- Whether a shipment of the request is ready or on the way. Read in its own statement once the request is locked,
-- so it sees a shipment committed while the lock was awaited.
SELECT EXISTS (SELECT 1 FROM shipments WHERE request_id = $1 AND status IN ('ready', 'on_the_way'))::boolean;

-- What a point has to make and the shipments offered after an order (#811, story #803). See
-- docs/operations/transfers/requests.md#what-a-point-has-to-make.

-- name: ToMakeLines :many
-- Each product asked by the accepted requests of a point needed on a day that have no shipment yet: by whom and
-- how much, with the product's name and unit and whether it has a recipe; by product name, then the request
-- accepted earlier first. An accepted request is never changed, so it was last updated when it was accepted.
SELECT r.id AS request_id, r.customer, COALESCE(cp.name, '')::text AS customer_point_name, r.customer_point_id,
       COALESCE(r.guest_name, '')::text AS guest_name, l.product_id, p.name, p.base_unit, l.quantity::text AS quantity,
       (p.recipe_yield IS NOT NULL AND EXISTS (SELECT 1 FROM recipe_lines rl WHERE rl.product_id = p.id))::boolean
           AS has_recipe
FROM requests r
JOIN request_lines l ON l.request_id = r.id
JOIN products p ON p.id = l.product_id
LEFT JOIN points cp ON cp.id = r.customer_point_id
WHERE r.point_id = @point_id AND r.status = 'accepted' AND r.needed_on = @day
  AND NOT EXISTS (SELECT 1 FROM shipments s WHERE s.request_id = r.id AND s.status <> 'cancelled')
ORDER BY p.name, p.id, r.updated_at, r.id;

-- name: WaitingRequests :many
-- The accepted requests asked of a point with no shipment yet, needed by a day or earlier, that hold one of the
-- products: the request needed earlier first, and of two for one day the one accepted earlier. With a guest's
-- fields, which a delivery copies.
SELECT r.id, r.customer, r.customer_point_id, COALESCE(cp.name, '')::text AS customer_point_name,
       COALESCE(r.guest_name, '')::text AS guest_name, COALESCE(r.guest_phone, '')::text AS guest_phone,
       COALESCE(r.guest_address, '')::text AS guest_address, COALESCE(r.delivery_price::text, '')::text AS delivery_price,
       COALESCE(r.payment_method, '')::text AS payment_method, r.needed_on, COALESCE(r.comment, '')::text AS comment
FROM requests r
LEFT JOIN points cp ON cp.id = r.customer_point_id
WHERE r.point_id = @point_id AND r.status = 'accepted' AND r.needed_on <= @day
  AND NOT EXISTS (SELECT 1 FROM shipments s WHERE s.request_id = r.id AND s.status <> 'cancelled')
  AND EXISTS (SELECT 1 FROM request_lines l WHERE l.request_id = r.id AND l.product_id = ANY(@products::uuid[]))
ORDER BY r.needed_on, r.updated_at, r.id;

-- name: WaitingRequestLines :many
-- What requests ask for, with each product's name and unit and a guest's external price, by name.
SELECT l.request_id, l.product_id, p.name, p.base_unit, l.quantity::text AS quantity,
       COALESCE(l.unit_price::text, '')::text AS unit_price
FROM request_lines l
JOIN products p ON p.id = l.product_id
WHERE l.request_id = ANY(@ids::uuid[])
ORDER BY l.request_id, p.name, l.id;
