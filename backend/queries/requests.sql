-- Requests between points (#806, story #803). See docs/operations/transfers/requests.md and shipments.md.

-- name: InsertRequest :one
-- A point's request to another point, new.
INSERT INTO requests (id, point_id, customer, customer_point_id, needed_on, comment, status, created_by, created_at,
                      updated_at)
VALUES (gen_random_uuid(), @point_id, 'point', @customer_point_id, @needed_on, sqlc.narg(comment), 'new', @created_by,
        @now, @now)
RETURNING id;

-- name: InsertRequestLine :one
INSERT INTO request_lines (id, request_id, product_id, quantity, created_at, updated_at)
VALUES (gen_random_uuid(), @request_id, @product_id, @quantity::numeric, @now, @now)
RETURNING id;

-- name: DeleteRequestLines :exec
DELETE FROM request_lines WHERE request_id = $1;

-- name: LockRequestToOrder :one
-- A point's request of the organisation, locked until the transaction ends, with its live order — one not cancelled —
-- when it has one (#924). Opening its order locks it the same way, so a decline and an order never cross.
SELECT r.id, r.point_id, r.customer_point_id, r.needed_on, COALESCE(r.comment, '')::text AS comment, r.status,
       r.updated_at,
       (SELECT o.id FROM orders o WHERE o.request_id = r.id AND o.status <> 'cancelled' LIMIT 1) AS live_order_id
FROM requests r
JOIN points p ON p.id = r.point_id
WHERE r.id = @id AND p.org_id = @org_id AND r.customer = 'point'
FOR UPDATE OF r;

-- name: UpdateRequest :exec
UPDATE requests SET needed_on = @needed_on, comment = sqlc.narg(comment), updated_at = @now WHERE id = @id;

-- name: SetRequestStatus :exec
UPDATE requests SET status = @status, decline_reason = sqlc.narg(decline_reason), updated_at = @now WHERE id = @id;

-- name: PointRequests :many
-- Requests of points, with the names of both, who asked, and whether it was made from restocking; one when its id is
-- given, else a list of the point (#1369): 'asked' — what it asked of others, open ones and with closed those
-- received, declined and cancelled too; 'new' — asked of it and waiting for its answer, those whose order was
-- cancelled included; 'answered' — asked of it and accepted, its order not cancelled, or declined. Each with its
-- order — the live one, else the latest — and that order's latest shipment (#924). Open ones, new or accepted and not
-- received, come first by the day they are needed, the others after them, the latest day first.
SELECT r.id, r.point_id, ap.name AS point_name, r.customer_point_id, cp.name AS customer_point_name,
       COALESCE(u.display_name, '')::text AS asked_by_name, r.needed_on, COALESCE(r.comment, '')::text AS comment,
       r.status, COALESCE(r.decline_reason, '')::text AS decline_reason, r.created_at, r.updated_at,
       EXISTS (SELECT 1 FROM restock_lines l WHERE l.request_id = r.id)::boolean AS from_restock,
       lo.id AS order_id, COALESCE(lo.number, 0)::integer AS order_number,
       COALESCE(lo.status, '')::text AS order_status, ls.id AS shipment_id,
       COALESCE(ls.status, '')::text AS shipment_status
FROM requests r
JOIN points ap ON ap.id = r.point_id
JOIN points cp ON cp.id = r.customer_point_id
LEFT JOIN users u ON u.id = r.created_by
LEFT JOIN LATERAL (SELECT o.id, o.number, o.status FROM orders o WHERE o.request_id = r.id
                   ORDER BY (o.status <> 'cancelled') DESC, o.created_at DESC, o.id LIMIT 1) lo ON true
LEFT JOIN LATERAL (SELECT s.id, s.status FROM shipments s WHERE s.order_id = lo.id
                   ORDER BY s.created_at DESC, (s.status IN ('ready', 'on_the_way')) DESC, s.id DESC LIMIT 1) ls ON true
WHERE r.customer = 'point'
  AND (r.id = sqlc.narg(id)::uuid
       OR (@list::text = 'asked' AND r.customer_point_id = @point_id
           AND (@closed::boolean
                OR (r.status IN ('new', 'accepted') AND COALESCE(ls.status, '') <> 'received')))
       OR (@list::text = 'new' AND r.point_id = @point_id
           AND (r.status = 'new' OR (r.status = 'accepted' AND COALESCE(lo.status, 'cancelled') = 'cancelled')))
       OR (@list::text = 'answered' AND r.point_id = @point_id
           AND (r.status = 'declined' OR (r.status = 'accepted' AND COALESCE(lo.status, 'cancelled') <> 'cancelled'))))
ORDER BY (r.status IN ('new', 'accepted') AND COALESCE(ls.status, '') <> 'received') DESC,
         CASE WHEN (r.status IN ('new', 'accepted') AND COALESCE(ls.status, '') <> 'received') THEN r.needed_on END ASC,
         CASE WHEN NOT (r.status IN ('new', 'accepted') AND COALESCE(ls.status, '') <> 'received') THEN r.needed_on END DESC,
         r.created_at, r.id;

-- name: RequestOrderLines :many
-- What the live orders of requests hold, in the order of their lines (#1369); a refund written on the order, such as
-- for what was missing at the receipt, is not what it holds.
SELECT o.request_id, l.product_id, p.name, p.base_unit, l.quantity::text AS quantity
FROM orders o
JOIN order_lines l ON l.order_id = o.id AND NOT l.is_refund
JOIN products p ON p.id = l.product_id
WHERE o.request_id = ANY(@ids::uuid[]) AND o.status <> 'cancelled'
ORDER BY o.request_id, l.position;

-- name: RequestLines :many
-- What requests ask for, with each product's name and unit, by name.
SELECT l.id, l.request_id, l.product_id, p.name, p.base_unit, l.quantity::text AS quantity
FROM request_lines l
JOIN products p ON p.id = l.product_id
WHERE l.request_id = ANY(@ids::uuid[])
ORDER BY l.request_id, p.name, l.id;

-- name: RequestsReceived :many
-- What came of each product on the received shipment of each request's order (#924): what was asked stays as
-- asked, and a line shows what came where it differs.
SELECT o.request_id, l.product_id, sum(COALESCE(l.accepted_quantity, l.quantity))::text AS came
FROM shipments s
JOIN orders o ON o.id = s.order_id
JOIN shipment_lines l ON l.shipment_id = s.id
WHERE o.request_id = ANY(@ids::uuid[]) AND s.status = 'received'
GROUP BY o.request_id, l.product_id;
