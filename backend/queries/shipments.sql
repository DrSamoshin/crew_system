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
-- The open shipments of a point that hold a product, oldest first, with the receiving point or the guest, as
-- their orders say (#945).
SELECT s.id, s.status, o.customer, COALESCE(cp.name, '')::text AS customer_point_name,
       COALESCE(o.guest_name, '')::text AS guest_name, l.quantity::text AS quantity, s.created_at
FROM shipment_lines l
JOIN shipments s ON s.id = l.shipment_id
JOIN orders o ON o.id = s.order_id
LEFT JOIN points cp ON cp.id = o.customer_point_id
WHERE s.point_id = @point_id AND l.product_id = @product_id AND s.status IN ('ready', 'on_the_way')
ORDER BY s.created_at, s.id;

-- name: LockShipment :one
-- A shipment of the organisation, locked until the transaction ends. To whom, the guest, the payment and the
-- comment are its order's (#911).
SELECT s.id, s.point_id, o.request_id, s.order_id, o.customer, o.customer_point_id, s.status, s.dispatched_at,
       COALESCE(o.guest_name, '')::text AS guest_name, COALESCE(o.guest_phone, '')::text AS guest_phone,
       COALESCE(o.guest_address, '')::text AS guest_address,
       COALESCE(o.delivery_price::text, '')::text AS delivery_price,
       COALESCE(t.method, '')::text AS payment_method, COALESCE(o.comment, '')::text AS comment
FROM shipments s
JOIN points p ON p.id = s.point_id
JOIN orders o ON o.id = s.order_id
LEFT JOIN order_transactions t ON t.order_id = o.id AND t.type = 'payment'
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

-- name: PointShipments :many
-- The shipments of a point, out and in, with the names of both points, by which order and the day needed; of one
-- status group and one direction when asked — cancelled with those not accepted; only one when its id is given.
-- To whom, the guest, the payment, the comment and the request are its order's (#911, #945). The list is ordered
-- by the caller.
SELECT s.id, s.point_id, sp.name AS point_name, o.request_id, s.order_id, o.number AS order_number,
       o.occurred_on AS order_date, o.needed_on,
       o.customer, o.customer_point_id, COALESCE(cp.name, '')::text AS customer_point_name,
       COALESCE(o.guest_name, '')::text AS guest_name, COALESCE(o.guest_phone, '')::text AS guest_phone,
       COALESCE(o.guest_address, '')::text AS guest_address,
       COALESCE(o.delivery_price::text, '')::text AS delivery_price,
       COALESCE(t.method, '')::text AS payment_method, COALESCE(o.comment, '')::text AS comment, s.status,
       s.dispatched_at, s.received_on, s.created_at, s.updated_at, sp.timezone AS point_timezone
FROM shipments s
JOIN points sp ON sp.id = s.point_id
JOIN orders o ON o.id = s.order_id
LEFT JOIN order_transactions t ON t.order_id = o.id AND t.type = 'payment'
LEFT JOIN points cp ON cp.id = o.customer_point_id
WHERE (s.point_id = @point_id AND @outgoing::boolean OR o.customer_point_id = @point_id AND @incoming::boolean)
  AND (sqlc.narg(status)::text IS NULL
       OR sqlc.narg(status)::text = 'open' AND s.status IN ('ready', 'on_the_way')
       OR sqlc.narg(status)::text = 'cancelled' AND s.status IN ('cancelled', 'not_accepted')
       OR s.status = sqlc.narg(status)::text)
  AND (sqlc.narg(id)::uuid IS NULL OR s.id = sqlc.narg(id)::uuid)
ORDER BY s.created_at DESC, s.id;

-- name: ShipmentLines :many
-- What shipments carry, with each product's name and unit, by name; a guest's price is its order's line's (#911).
SELECT l.id, l.shipment_id, l.product_id, p.name, p.base_unit, l.quantity::text AS quantity,
       COALESCE(l.accepted_quantity::text, '')::text AS accepted_quantity,
       COALESCE((SELECT ol.unit_price::text FROM order_lines ol
                 WHERE ol.order_id = s.order_id AND ol.product_id = l.product_id AND NOT ol.is_refund LIMIT 1),
                '')::text AS unit_price
FROM shipment_lines l
JOIN shipments s ON s.id = l.shipment_id
JOIN products p ON p.id = l.product_id
WHERE l.shipment_id = ANY(@ids::uuid[])
ORDER BY l.shipment_id, p.name, l.id;

-- name: StoredCard :one
-- A card of the organisation as a shipment reads it: its name and unit and whether it is kept in stock.
SELECT id, name, base_unit, is_stored FROM products WHERE org_id = @org_id AND id = @id AND deleted_at IS NULL;

-- name: ReceiveShipment :exec
-- A shipment received (#809): received_on is the sender's day.
UPDATE shipments SET status = 'received', received_on = @received_on, received_by = @received_by, updated_at = @now
WHERE id = @id;

-- name: SetShipmentLineAccepted :exec
UPDATE shipment_lines SET accepted_quantity = @accepted::numeric, updated_at = @now WHERE id = @id;

-- name: ShipmentSettled :many
-- What a received shipment's receipt settled, per product: the amounts of its transfer_in movements (#887), the same
-- figure at both points. Never the sender's cost.
SELECT product_id, sum(amount)::text AS amount
FROM stock_movements
WHERE shipment_id = @shipment_id AND type = 'transfer_in'
GROUP BY product_id;

-- name: OrderSentCosts :many
-- What the goods an order sent to another point cost, per product, as they left (#1313): the quantity, what it really
-- cost the points that made it, empty when a part of it came from an own point at one price, and the VAT in that
-- (#1320).
SELECT product_id, (-quantity)::text AS quantity,
       (CASE WHEN made_amount IS NOT NULL THEN (-made_amount)::text
             WHEN internal_amount = 0 THEN (-amount)::text
             ELSE '' END)::text AS made_amount,
       (CASE WHEN made_amount IS NOT NULL THEN -made_vat_amount ELSE -vat_amount END)::text AS made_vat_amount
FROM stock_movements
WHERE order_id = @order_id AND type = 'transfer_out';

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
