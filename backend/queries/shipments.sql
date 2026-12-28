-- Shipments between points and the reserve (#808, story #803). See docs/operations/transfers/shipment-and-receipt.md
-- and shipments.md.

-- name: LockProductBatches :many
-- The batches of a product at a point, locked until the transaction ends, so two shipments never reserve the same
-- goods; with what is on hand. In the FIFO order, as every walk locks them, so two never wait on each other.
SELECT id, quantity::text AS quantity FROM stock_balances
WHERE point_id = @point_id AND product_id = @product_id
ORDER BY created_at, id
FOR UPDATE;

-- name: ReservedAt :many
-- What the open shipments of a point — ready or on the way — hold of each product, leaving one shipment out when
-- given: the reserve. No table holds it.
SELECT l.product_id, sum(l.quantity)::text AS reserved
FROM shipment_lines l
JOIN shipments s ON s.id = l.shipment_id
WHERE s.point_id = @point_id AND s.status IN ('ready', 'on_the_way')
  AND (sqlc.narg(except_id)::uuid IS NULL OR s.id <> sqlc.narg(except_id)::uuid)
GROUP BY l.product_id;

-- name: ReservingShipments :many
-- The open shipments of a point that hold a product, oldest first, with the receiving point or the guest.
SELECT s.id, s.status, COALESCE(s.customer, '')::text AS customer,
       COALESCE(cp.name, '')::text AS customer_point_name,
       COALESCE(s.guest_name, '')::text AS guest_name, l.quantity::text AS quantity, s.created_at
FROM shipment_lines l
JOIN shipments s ON s.id = l.shipment_id
LEFT JOIN points cp ON cp.id = s.customer_point_id
WHERE s.point_id = @point_id AND l.product_id = @product_id AND s.status IN ('ready', 'on_the_way')
ORDER BY s.created_at, s.id;

-- name: InsertShipment :one
-- A shipment to another point, ready, by a request or not.
INSERT INTO shipments (id, point_id, request_id, customer, customer_point_id, comment, status, created_by, created_at,
                       updated_at)
VALUES (gen_random_uuid(), @point_id, sqlc.narg(request_id), 'point', @customer_point_id, sqlc.narg(comment), 'ready',
        @created_by, @now, @now)
RETURNING id;

-- name: InsertGuestShipment :one
-- A delivery to a guest, ready, by a guest's request or not (#810); paid when the way it was paid is given.
INSERT INTO shipments (id, point_id, request_id, customer, guest_name, guest_phone, guest_address, delivery_price,
                       payment_method, comment, status, created_by, created_at, updated_at)
VALUES (gen_random_uuid(), @point_id, sqlc.narg(request_id), 'guest', @guest_name, @guest_phone, @guest_address,
        @delivery_price::numeric, sqlc.narg(payment_method), sqlc.narg(comment), 'ready', @created_by, @now, @now)
RETURNING id;

-- name: InsertShipmentLine :one
-- A line; a guest's carries the external price when it was added (#810).
INSERT INTO shipment_lines (id, shipment_id, product_id, quantity, unit_price, created_at, updated_at)
VALUES (gen_random_uuid(), @shipment_id, @product_id, @quantity::numeric, sqlc.narg(unit_price)::numeric, @now, @now)
RETURNING id;

-- name: DeleteShipmentLines :exec
DELETE FROM shipment_lines WHERE shipment_id = $1;

-- name: LockShipment :one
-- A shipment of the organisation, locked until the transaction ends. To whom, the guest, the payment and the
-- comment are its order's (#911); a shipment made by hand before keeps its own.
SELECT s.id, s.point_id, s.request_id, s.order_id, COALESCE(o.customer, s.customer, '')::text AS customer,
       COALESCE(o.customer_point_id, s.customer_point_id) AS customer_point_id, s.status, s.dispatched_at,
       COALESCE(o.guest_name, s.guest_name, '')::text AS guest_name,
       COALESCE(o.guest_phone, s.guest_phone, '')::text AS guest_phone,
       COALESCE(o.guest_address, s.guest_address, '')::text AS guest_address,
       COALESCE(o.delivery_price::text, s.delivery_price::text, '')::text AS delivery_price,
       COALESCE(o.payment_method, s.payment_method, '')::text AS payment_method,
       COALESCE(o.comment, s.comment, '')::text AS comment
FROM shipments s
JOIN points p ON p.id = s.point_id
LEFT JOIN orders o ON o.id = s.order_id
WHERE s.id = @id AND p.org_id = @org_id
FOR UPDATE OF s;

-- name: NotAcceptShipment :exec
-- A guest's delivery on the way that the guest did not take (#911).
UPDATE shipments SET status = 'not_accepted', updated_at = @now WHERE id = @id;

-- name: SetOrderGuest :exec
-- The guest and the comment of an order whose delivery has not left (#911).
UPDATE orders SET guest_name = @guest_name, guest_phone = @guest_phone, guest_address = @guest_address,
    comment = sqlc.narg(comment), updated_at = @now
WHERE id = @id;

-- name: SendShipment :exec
UPDATE shipments SET status = 'on_the_way', dispatched_at = @now, updated_at = @now WHERE id = @id;

-- name: CancelShipment :exec
UPDATE shipments SET status = 'cancelled', updated_at = @now WHERE id = @id;

-- name: SetShipmentPayment :exec
-- How a delivery to a guest was paid (#810), recorded once.
UPDATE shipments SET payment_method = @payment_method, updated_at = @now WHERE id = @id;

-- name: UpdateShipmentGuest :exec
-- The guest, the comment and the delivery price of a ready delivery (#810).
UPDATE shipments
SET guest_name = @guest_name, guest_phone = @guest_phone, guest_address = @guest_address,
    delivery_price = @delivery_price::numeric, comment = sqlc.narg(comment), updated_at = @now
WHERE id = @id;

-- name: PointShipments :many
-- The shipments of a point, out and in, with the names of both points, by which order and the day needed; of one
-- status group and one direction when asked — cancelled with those not accepted; only one when its id is given.
-- To whom, the guest, the payment and the comment are its order's (#911); a shipment made by hand before keeps its
-- own. The list is ordered by the caller.
SELECT s.id, s.point_id, sp.name AS point_name, s.request_id, s.order_id, COALESCE(o.number, 0)::integer AS order_number,
       COALESCE(o.needed_on, r.needed_on) AS needed_on, COALESCE(o.customer, s.customer, '')::text AS customer,
       COALESCE(o.customer_point_id, s.customer_point_id) AS customer_point_id,
       COALESCE(cp.name, '')::text AS customer_point_name, COALESCE(o.guest_name, s.guest_name, '')::text AS guest_name,
       COALESCE(o.guest_phone, s.guest_phone, '')::text AS guest_phone,
       COALESCE(o.guest_address, s.guest_address, '')::text AS guest_address,
       COALESCE(o.delivery_price::text, s.delivery_price::text, '')::text AS delivery_price,
       COALESCE(o.payment_method, s.payment_method, '')::text AS payment_method,
       COALESCE(o.comment, s.comment, '')::text AS comment, s.status, s.dispatched_at, s.received_on, s.created_at,
       s.updated_at, sp.timezone AS point_timezone
FROM shipments s
JOIN points sp ON sp.id = s.point_id
LEFT JOIN orders o ON o.id = s.order_id
LEFT JOIN points cp ON cp.id = COALESCE(o.customer_point_id, s.customer_point_id)
LEFT JOIN requests r ON r.id = s.request_id
WHERE (s.point_id = @point_id AND @outgoing::boolean
       OR COALESCE(o.customer_point_id, s.customer_point_id) = @point_id AND @incoming::boolean)
  AND (sqlc.narg(status)::text IS NULL
       OR sqlc.narg(status)::text = 'open' AND s.status IN ('ready', 'on_the_way')
       OR sqlc.narg(status)::text = 'cancelled' AND s.status IN ('cancelled', 'not_accepted')
       OR s.status = sqlc.narg(status)::text)
  AND (sqlc.narg(id)::uuid IS NULL OR s.id = sqlc.narg(id)::uuid)
ORDER BY s.created_at DESC, s.id;

-- name: ShipmentLines :many
-- What shipments carry, with each product's name and unit, by name; a guest's price is its order's line's (#911),
-- or the shipment's own for one made by hand before.
SELECT l.id, l.shipment_id, l.product_id, p.name, p.base_unit, l.quantity::text AS quantity,
       COALESCE(l.accepted_quantity::text, '')::text AS accepted_quantity,
       COALESCE(l.unit_price::text,
                (SELECT ol.unit_price::text FROM order_lines ol
                 WHERE ol.order_id = s.order_id AND ol.product_id = l.product_id AND NOT ol.is_refund LIMIT 1),
                '')::text AS unit_price
FROM shipment_lines l
JOIN shipments s ON s.id = l.shipment_id
JOIN products p ON p.id = l.product_id
WHERE l.shipment_id = ANY(@ids::uuid[])
ORDER BY l.shipment_id, p.name, l.id;

-- name: StoredCard :one
-- A card of the organisation as a shipment reads it: its name and unit and whether it is kept in stock.
SELECT id, name, base_unit, is_stored FROM products WHERE org_id = @org_id AND id = @id;

-- name: ReceiveShipment :exec
-- A shipment received (#809): received_on is the sender's day.
UPDATE shipments SET status = 'received', received_on = @received_on, received_by = @received_by, updated_at = @now
WHERE id = @id;

-- name: SetShipmentLineAccepted :exec
UPDATE shipment_lines SET accepted_quantity = @accepted::numeric, updated_at = @now WHERE id = @id;

-- name: SenderProfit :many
-- What each received shipment of a point brought it between two of its days (#809): what entered the receivers
-- less what left the point, by the shipments' movements. The month report reads it; a shipment never answers it.
-- Only a shipment made by hand before orders (#939): the road of an order brings its income when the order is
-- completed.
SELECT s.id, s.received_on,
       (SELECT COALESCE(sum(m.amount), 0) FROM stock_movements m WHERE m.shipment_id = s.id AND m.type = 'transfer_in')::text
           AS entered,
       (SELECT COALESCE(-sum(m.amount), 0) FROM stock_movements m WHERE m.shipment_id = s.id AND m.type = 'transfer_out')::text
           AS left_at_cost
FROM shipments s
WHERE s.point_id = @point_id AND s.status = 'received' AND s.customer = 'point' AND s.order_id IS NULL
  AND s.received_on BETWEEN @from_day AND @to_day
ORDER BY s.received_on, s.id;

-- name: DeliveryIncome :many
-- What each delivered delivery of a point brought it between two of its days (#810): its lines, unit_price × quantity
-- with the price of a kilogram, litre or piece, and its delivery price; on the day it was delivered. A cancelled or not
-- accepted delivery is never income. It is there for the month report.
SELECT s.id, s.received_on, s.delivery_price::text AS delivery_price, l.quantity::text AS quantity,
       l.unit_price::text AS unit_price, p.base_unit
FROM shipments s
JOIN shipment_lines l ON l.shipment_id = s.id
JOIN products p ON p.id = l.product_id
WHERE s.point_id = @point_id AND s.status = 'received' AND s.customer = 'guest'
  AND s.received_on BETWEEN @from_day AND @to_day
ORDER BY s.received_on, s.id, l.id;

-- name: ShipmentSettled :many
-- What a received shipment's receipt settled, per product: the amounts of its transfer_in movements (#887), the same
-- figure at both points. Never the sender's cost.
SELECT product_id, sum(amount)::text AS amount
FROM stock_movements
WHERE shipment_id = @shipment_id AND type = 'transfer_in'
GROUP BY product_id;

-- name: OnTheWayAt :one
-- What shipments of a point carried of a product on the way at a moment, for a count of the same day, or at the end
-- of a day of the point, for an earlier one (#812): sent by then and not yet received or cancelled. A shipment is
-- received or cancelled when it was last updated: nothing may change it after that, or this reads it wrong. Received on a day of the sender,
-- the day its movements stand on.
SELECT COALESCE(sum(l.quantity), 0)::text AS quantity
FROM shipment_lines l
JOIN shipments s ON s.id = l.shipment_id
JOIN points p ON p.id = s.point_id
WHERE s.point_id = @point_id AND l.product_id = @product_id AND s.dispatched_at IS NOT NULL
  AND (sqlc.narg(until)::timestamptz IS NULL
       OR s.dispatched_at <= sqlc.narg(until)::timestamptz
          AND (s.status = 'on_the_way' OR s.updated_at > sqlc.narg(until)::timestamptz))
  AND (sqlc.narg(day)::date IS NULL
       OR timezone(p.timezone, s.dispatched_at)::date <= sqlc.narg(day)::date
          AND (s.status = 'on_the_way'
               OR s.status = 'received' AND s.received_on > sqlc.narg(day)::date
               OR s.status = 'cancelled' AND timezone(p.timezone, s.updated_at)::date > sqlc.narg(day)::date));

-- name: ReadyAt :one
-- What the shipments of the orders of a point held of a product ready to go at a moment, for a count of the same
-- day, or at the end of a day of the point, for an earlier one (#940): made by then and not yet sent, received or
-- cancelled. Their goods left stock when the order was completed, and still stand on the shelf. A shipment leaves
-- ready when it is sent, or else when it was last updated.
SELECT COALESCE(sum(l.quantity), 0)::text AS quantity
FROM shipment_lines l
JOIN shipments s ON s.id = l.shipment_id
JOIN points p ON p.id = s.point_id
WHERE s.point_id = @point_id AND l.product_id = @product_id AND s.order_id IS NOT NULL
  AND (sqlc.narg(until)::timestamptz IS NULL
       OR s.created_at <= sqlc.narg(until)::timestamptz
          AND (COALESCE(s.dispatched_at, CASE WHEN s.status <> 'ready' THEN s.updated_at END) IS NULL
               OR COALESCE(s.dispatched_at, CASE WHEN s.status <> 'ready' THEN s.updated_at END) > sqlc.narg(until)::timestamptz))
  AND (sqlc.narg(day)::date IS NULL
       OR timezone(p.timezone, s.created_at)::date <= sqlc.narg(day)::date
          AND (COALESCE(s.dispatched_at, CASE WHEN s.status <> 'ready' THEN s.updated_at END) IS NULL
               OR timezone(p.timezone, COALESCE(s.dispatched_at, CASE WHEN s.status <> 'ready' THEN s.updated_at END))::date > sqlc.narg(day)::date));
