-- Orders to stock (#796, story #791). See docs/operations/selling/order.md and orders.md.

-- name: LockPointForOrder :one
-- The point, locked while an order's number is taken, so two orders at once never share one.
SELECT id FROM points WHERE id = $1 FOR UPDATE;

-- name: InsertOrder :one
-- An order to stock, its number taken inside the insert: per point and day, one sequence for every type.
INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, created_by, created_at, updated_at)
SELECT gen_random_uuid(), @point_id, COALESCE(max(o.number), 0) + 1, @occurred_on, 'to_stock', 'point', 'open',
       sqlc.narg(created_by), @now, @now
FROM orders o WHERE o.point_id = @point_id AND o.occurred_on = @occurred_on
RETURNING id, number;

-- name: InsertOrderLine :one
INSERT INTO order_lines (id, order_id, position, product_id, quantity, created_at)
VALUES (gen_random_uuid(), @order_id, @position, @product_id, @quantity::numeric, @now)
RETURNING id;

-- name: DeleteOrderLines :exec
DELETE FROM order_lines WHERE order_id = $1;

-- name: LockOrder :one
-- An order to stock at the point, with who opened it, locked until the transaction ends.
SELECT o.id, o.number, o.occurred_on, o.status, o.created_by, COALESCE(u.display_name, '')::text AS created_by_name,
       o.completed_at, o.created_at
FROM orders o
LEFT JOIN users u ON u.id = o.created_by
WHERE o.id = @id AND o.point_id = @point_id AND o.type = 'to_stock'
FOR UPDATE OF o;

-- name: OrderLines :many
-- The lines of orders, of each in their order, with each product's name and unit; refund rows left out. Of an
-- order to ship for a guest the price and total (#938), and as from_stock what it takes of the product itself,
-- as GuestOrderLines says; whether the card is deleted, so nothing of it comes back into stock (#1392).
SELECT l.order_id, l.id, l.position, l.product_id, p.name, p.base_unit, l.quantity::text AS quantity,
       COALESCE(l.made_quantity::text, '')::text AS made_quantity,
       (l.quantity * (CASE WHEN o.status = 'completed'
            THEN EXISTS (SELECT 1 FROM stock_movements m
                WHERE m.order_id = o.id AND m.product_id = l.product_id AND m.type = 'sale')
            ELSE p.is_stored END)::int)::text AS from_stock,
       COALESCE(l.unit_price::text, '')::text AS unit_price, COALESCE(l.total::text, '')::text AS total,
       COALESCE(l.discount_amount::text, '')::text AS discount_amount,
       (p.deleted_at IS NOT NULL)::boolean AS card_deleted
FROM order_lines l
JOIN orders o ON o.id = l.order_id
JOIN products p ON p.id = l.product_id
WHERE l.order_id = ANY(@ids::uuid[]) AND NOT l.is_refund
ORDER BY l.order_id, l.position;

-- name: SetOrderStatus :exec
UPDATE orders SET status = @status, updated_at = @now WHERE id = @id;

-- name: PointOrders :many
-- The orders of a point of the types given, newest first, with who opened them and for whom; of one status
-- when asked.
SELECT o.id, o.number, o.occurred_on, o.type, o.customer, o.status,
       COALESCE(u.display_name, '')::text AS created_by_name, o.completed_at, o.customer_point_id,
       COALESCE(cp.name, '')::text AS customer_point_name, COALESCE(o.guest_name, '')::text AS guest_name,
       o.needed_on, o.request_id, COALESCE(o.total::text, '')::text AS total, o.delivery_refunded_on
FROM orders o
LEFT JOIN users u ON u.id = o.created_by
LEFT JOIN points cp ON cp.id = o.customer_point_id
WHERE o.point_id = @point_id AND o.type = ANY(@types::text[])
  AND (sqlc.narg(status)::text IS NULL OR o.status = sqlc.narg(status)::text)
ORDER BY o.occurred_on DESC, o.number DESC;

-- name: GetOrders :many
-- Orders of the point, those of the ids and of any of the types given, with who opened each and for whom (#938);
-- who wrote the request it came from and, of one cancelled while it was open, when: nothing changes a cancelled
-- order after that (#1367).
SELECT o.id, o.number, o.occurred_on, o.type, o.customer, o.status,
       COALESCE(u.display_name, '')::text AS created_by_name, o.completed_at, o.customer_point_id,
       COALESCE(cp.name, '')::text AS customer_point_name, COALESCE(o.guest_name, '')::text AS guest_name,
       COALESCE(o.guest_phone, '')::text AS guest_phone, COALESCE(o.guest_address, '')::text AS guest_address,
       COALESCE(o.delivery_price::text, '')::text AS delivery_price, o.needed_on,
       COALESCE(o.comment, '')::text AS comment, o.request_id, COALESCE(o.total::text, '')::text AS total,
       COALESCE(t.method, '')::text AS payment_method, o.delivery_refunded_on, o.created_at, o.updated_at,
       COALESCE(ru.display_name, '')::text AS requested_by_name
FROM orders o
LEFT JOIN users u ON u.id = o.created_by
LEFT JOIN order_transactions t ON t.order_id = o.id AND t.type = 'payment'
LEFT JOIN points cp ON cp.id = o.customer_point_id
LEFT JOIN requests r ON r.id = o.request_id
LEFT JOIN users ru ON ru.id = r.created_by
WHERE o.id = ANY(@ids::uuid[]) AND o.point_id = @point_id AND o.type = ANY(@types::text[]);

-- name: InsertShipmentOrder :one
-- An order to ship, open, its number taken inside the insert as InsertOrder takes it (#938).
INSERT INTO orders (id, point_id, number, occurred_on, type, customer, customer_point_id, guest_name, guest_phone,
                    guest_address, delivery_price, needed_on, comment, total, request_id, status, created_by,
                    created_at, updated_at)
SELECT gen_random_uuid(), @point_id, COALESCE(max(o.number), 0) + 1, @occurred_on, 'shipment', @customer,
       sqlc.narg(customer_point_id), sqlc.narg(guest_name), sqlc.narg(guest_phone), sqlc.narg(guest_address),
       sqlc.narg(delivery_price)::numeric, @needed_on, sqlc.narg(comment), sqlc.narg(total)::numeric,
       sqlc.narg(request_id), 'open', sqlc.narg(created_by), @now, @now
FROM orders o WHERE o.point_id = @point_id AND o.occurred_on = @occurred_on
RETURNING id, number;

-- name: InsertShipmentOrderLine :one
-- A line of an order to ship, and for a guest the external price and total (#938).
INSERT INTO order_lines (id, order_id, position, product_id, quantity, unit_price, total, created_at)
VALUES (gen_random_uuid(), @order_id, @position, @product_id, @quantity::numeric,
        sqlc.narg(unit_price)::numeric, sqlc.narg(total)::numeric, @now)
RETURNING id;

-- name: RequestLineQuantities :many
-- What requests asked for, by product: what an order from one shows as asked (#938).
SELECT request_id, product_id, quantity::text AS quantity FROM request_lines WHERE request_id = ANY(@ids::uuid[]);

-- name: OrderMovements :many
-- What an order's movements moved, by product and type, its cancellations left out: the ingredients it
-- used and the products it made, at their amounts.
SELECT product_id, type, sum(quantity)::text AS quantity, sum(amount)::text AS amount
FROM stock_movements
WHERE order_id = $1 AND cancels_id IS NULL
GROUP BY product_id, type;

-- name: MakeableCard :one
-- A card of the organisation as an order to stock reads it: its name and unit, whether it is kept in
-- stock and whether it has a recipe; whether it is a consumable (#1105).
SELECT p.id, p.name, p.base_unit, p.is_stored, p.is_active, p.is_consumable,
       (p.recipe_yield IS NOT NULL AND EXISTS (SELECT 1 FROM recipe_lines l WHERE l.product_id = p.id))::boolean
           AS has_recipe
FROM products p WHERE p.org_id = @org_id AND p.id = @id AND p.deleted_at IS NULL
FOR KEY SHARE OF p;

-- name: OnHandOf :many
-- What is on hand of each of the cards at the point: the sum of its batches.
SELECT product_id, sum(quantity)::text AS on_hand
FROM stock_balances
WHERE point_id = @point_id AND product_id = ANY(@ids::uuid[])
GROUP BY product_id;

-- name: SetOrderLineMade :exec
UPDATE order_lines SET made_quantity = @made::numeric WHERE id = @id;

-- name: MarkOrderCompleted :exec
-- An order to stock stands on its own day: completed_on is its occurred_on (docs/operations/selling/orders.md#orders).
UPDATE orders SET status = 'completed', completed_at = @now,
       completed_on = CASE WHEN type = 'to_stock' THEN occurred_on ELSE completed_on END, updated_at = @now
WHERE id = @id;

-- name: OrderMovementRows :many
-- The movements of a completed order, its cancellations left out, in the order they were written, with the part
-- of each amount from goods of own points (#1149), what it really cost, empty when not known (#1313), and the VAT in
-- both (#1320).
SELECT id, product_id, type, quantity::text AS quantity, amount::text AS amount,
       internal_amount::text AS internal_amount, COALESCE(made_amount::text, '')::text AS made_amount,
       vat_amount::text AS vat_amount, made_vat_amount::text AS made_vat_amount
FROM stock_movements
WHERE order_id = $1 AND cancels_id IS NULL
ORDER BY created_at, id;

-- name: OrderCancellations :many
-- When completed orders were cancelled and by whom: the first cancelling movement of each; none for an order
-- cancelled while open.
SELECT DISTINCT ON (m.order_id) m.order_id, m.created_at, COALESCE(u.display_name, '')::text AS cancelled_by_name
FROM stock_movements m
LEFT JOIN users u ON u.id = m.user_id
WHERE m.order_id = ANY(@ids::uuid[]) AND m.cancels_id IS NOT NULL
ORDER BY m.order_id, m.created_at, m.id;

-- name: ReturnToBatch :exec
-- Goods put back into a batch without making them an arrival: what a cancelled order took.
UPDATE stock_balances SET quantity = quantity + @quantity::numeric, updated_at = @now WHERE id = @id;

-- name: OpenOrderLinesAt :many
-- The lines of the open orders of a point, oldest order first and each in its order, with for whom: what the
-- reserve is read from (#923). See docs/operations/stock/balances.md#on-hand-reserved-available.
SELECT o.id AS order_id, o.number, o.type, o.customer, o.occurred_on, o.created_at,
       COALESCE(cp.name, '')::text AS customer_point_name, COALESCE(o.guest_name, '')::text AS guest_name,
       l.position, l.product_id, p.name AS product_name, l.quantity::text AS quantity,
       p.is_stored
FROM orders o
JOIN order_lines l ON l.order_id = o.id AND NOT l.is_refund
JOIN products p ON p.id = l.product_id
LEFT JOIN points cp ON cp.id = o.customer_point_id
WHERE o.point_id = @point_id AND o.status IN ('open', 'assembled')
ORDER BY o.created_at, o.occurred_on, o.number, o.id, l.position;

-- name: LockOrderOfTypes :one
-- An order of the point of any of the types given, locked until the transaction ends, with what a change
-- of it reads (#925).
SELECT o.id, o.number, o.occurred_on, o.type, o.customer, o.status, o.request_id, o.customer_point_id,
       COALESCE(o.guest_name, '')::text AS guest_name, COALESCE(o.guest_phone, '')::text AS guest_phone,
       COALESCE(o.guest_address, '')::text AS guest_address,
       COALESCE(o.delivery_price::text, '')::text AS delivery_price, o.needed_on,
       COALESCE(o.comment, '')::text AS comment, COALESCE(o.total::text, '')::text AS total,
       o.delivery_refunded_on
FROM orders o
WHERE o.id = @id AND o.point_id = @point_id AND o.type = ANY(@types::text[])
FOR UPDATE OF o;

-- name: SetOrderHead :exec
-- An open order's type, for whom, the day needed, the comment and a guest's total (#925).
UPDATE orders
SET type = @type, customer = @customer, customer_point_id = sqlc.narg(customer_point_id),
    guest_name = sqlc.narg(guest_name), guest_phone = sqlc.narg(guest_phone),
    guest_address = sqlc.narg(guest_address), delivery_price = sqlc.narg(delivery_price)::numeric,
    needed_on = sqlc.narg(needed_on), comment = sqlc.narg(comment), total = sqlc.narg(total)::numeric,
    updated_at = @now
WHERE id = @id;

-- name: SetOrderLineTotal :exec
-- A line's total, written when an order to another point is completed: the internal price of the batches it
-- took (#926).
UPDATE order_lines SET total = @total::numeric WHERE id = @id;

-- name: MarkShipmentOrderCompleted :exec
-- An order to ship completed on the point's day, with the order's total (#926); how a guest paid is in its payment, not
-- here (#1367).
UPDATE orders SET status = 'completed', completed_at = @now, completed_on = @completed_on,
    total = @total::numeric, updated_at = @now
WHERE id = @id;

-- name: InsertOrderShipment :one
-- The shipment of a completed order to ship, ready to go (#926).
INSERT INTO shipments (id, point_id, order_id, status, created_by, created_at, updated_at)
VALUES (gen_random_uuid(), @point_id, @order_id, 'ready', @created_by, @now, @now)
RETURNING id;

-- name: InsertOrderShipmentLine :one
-- A line of the shipment of an order: exactly what the order holds of a product (#926).
INSERT INTO shipment_lines (id, shipment_id, product_id, quantity, created_at, updated_at)
VALUES (gen_random_uuid(), @shipment_id, @product_id, @quantity::numeric, @now, @now)
RETURNING id;

-- name: ShipmentsOfOrders :many
-- The latest shipment of each order, with its status (#926); of two made at once the open one, as an order has at
-- most one open (#927).
SELECT DISTINCT ON (order_id) order_id, id, status FROM shipments WHERE order_id = ANY(@ids::uuid[])
ORDER BY order_id, created_at DESC, (status IN ('ready', 'on_the_way')) DESC, id DESC;

-- name: OrdersCameIn :many
-- What the products of completed orders to stock came in at, by order; none for an order that made nothing.
SELECT order_id, sum(amount)::text AS amount FROM stock_movements
WHERE order_id = ANY(@ids::uuid[]) AND type = 'made' AND cancels_id IS NULL
GROUP BY order_id;

-- name: OrdersLeftStock :many
-- What the goods of completed orders cost as they left stock: their transfer_out and sale movements (#926); none for
-- an order that has no such movement.
SELECT order_id, COALESCE(-sum(amount), 0)::text AS cost FROM stock_movements
WHERE order_id = ANY(@ids::uuid[]) AND type IN ('transfer_out', 'sale') AND cancels_id IS NULL
GROUP BY order_id;

-- name: InsertRefundLine :one
-- A refund row of an order line (#939): it copies the line's position, product and price and points back at it,
-- for the quantity given back at the total given, dated on the point's day; whether the goods came back. Of a
-- guest's line it copies the name, the category and the discount too, with its share of the money taken off, and
-- keeps the reason given (#1123); its VAT is by the rate of the line (#1321).
INSERT INTO order_lines (id, order_id, position, product_id, quantity, name, category_name, unit_price, discount_id,
                         discount_name, discount_amount, total, is_refund, original_line_id, returned_to_stock,
                         refunded_on, refund_reason, vat_rate, created_at)
SELECT gen_random_uuid(), l.order_id, l.position, l.product_id, @quantity::numeric, l.name, l.category_name,
       l.unit_price, l.discount_id, l.discount_name, sqlc.narg(discount_amount)::numeric, @total::numeric, true, l.id,
       @returned_to_stock, @refunded_on, sqlc.narg(refund_reason), l.vat_rate, @now
FROM order_lines l
WHERE l.id = @original_id
RETURNING id;

-- name: ToMakeOrderLines :many
-- The lines of the open orders of a point for guests and for other points for a day (#1365): the day they are needed,
-- or the day they were written when none is said; with for whom, the product's name and unit. By product name, then
-- the order opened first. Orders to stock are not in it.
SELECT o.id AS order_id, o.number, o.type, o.customer, o.customer_point_id,
       COALESCE(cp.name, '')::text AS customer_point_name, COALESCE(o.guest_name, '')::text AS guest_name,
       l.product_id, p.name, p.base_unit, l.quantity::text AS quantity
FROM orders o
JOIN order_lines l ON l.order_id = o.id AND NOT l.is_refund
JOIN products p ON p.id = l.product_id
LEFT JOIN points cp ON cp.id = o.customer_point_id
WHERE o.point_id = @point_id AND o.status IN ('open', 'assembled') AND o.type <> 'to_stock'
  AND COALESCE(o.needed_on, o.occurred_on) = @day
ORDER BY p.name, p.id, o.created_at, o.number, o.id, l.position;

-- name: OrderRefunds :many
-- The refund rows of orders (#927), the system's included, of each in the order they were made: what of which line
-- was given back, at what sum, whether the goods came back into stock, and the day; the reason, when and who made each,
-- as SaleOrderRefunds reads it, nobody for the system's (#1367).
SELECT l.order_id, l.id, l.original_line_id, l.product_id, p.name, p.base_unit, l.quantity::text AS quantity,
       COALESCE(l.total::text, '')::text AS total, COALESCE(l.returned_to_stock, false)::boolean AS returned_to_stock,
       l.refunded_on, COALESCE(l.discount_amount::text, '')::text AS discount_amount,
       COALESCE(l.refund_reason, '')::text AS reason, l.created_at, COALESCE(w.name, '')::text AS refunded_by_name
FROM order_lines l
JOIN products p ON p.id = l.product_id
LEFT JOIN LATERAL (
    SELECT u.display_name AS name
    FROM audit_records r
    JOIN users u ON u.id = r.user_id
    WHERE r.target_id = l.order_id AND r.payload -> 'after' ? ('order_lines/' || l.id::text)
    ORDER BY r.occurred_at LIMIT 1
) w ON true
WHERE l.order_id = ANY(@ids::uuid[]) AND l.is_refund
ORDER BY l.order_id, l.created_at, l.id;

-- name: OrderShipmentStatuses :many
-- The statuses of every shipment of an order, the latest first, as ShipmentsOfOrders orders them (#927).
SELECT status FROM shipments WHERE order_id = $1
ORDER BY created_at DESC, (status IN ('ready', 'on_the_way')) DESC, id DESC;

-- name: SetDeliveryRefunded :exec
-- A guest's delivery price given back, whole, on the point's day (#927).
UPDATE orders SET delivery_refunded_on = @day, updated_at = @now WHERE id = @id;

-- name: SaleProducts :many
-- The shown products of the organisation with an external price in force at the point on the day, not empty,
-- by category and name, with their category: what is sold at the point (#1117). With a recipe or without.
-- See docs/web/sales.md#new-order.
SELECT p.id, p.name, p.base_unit, p.category_id, c.name AS category_name, x.price::text AS price
FROM products p
JOIN product_categories c ON c.id = p.category_id
JOIN LATERAL (
    SELECT pp.price FROM product_point_prices pp
    WHERE pp.product_id = p.id AND pp.point_id = @point_id AND pp.kind = 'external' AND pp.starts_on <= @day
    ORDER BY pp.starts_on DESC LIMIT 1
) x ON x.price IS NOT NULL
WHERE p.org_id = @org_id AND p.is_sold AND p.is_active AND p.deleted_at IS NULL
ORDER BY LOWER(c.name), c.id, LOWER(p.name), p.id;

-- name: SaleProduct :one
-- A product of the organisation as a guest's order reads it: whether it is sold and shown, kept in stock, and
-- its category's name (#1117); the rate of its sales, null while it follows the organisation's (#1321).
SELECT p.id, p.name, p.base_unit, p.is_sold, p.is_active, p.is_stored, p.vat_rate, c.name AS category_name
FROM products p
JOIN product_categories c ON c.id = p.category_id
WHERE p.org_id = @org_id AND p.id = @id AND p.deleted_at IS NULL
FOR KEY SHARE OF p;

-- name: InsertGuestOrder :one
-- A guest's order on site or to go, written paid and open, its number taken inside the insert as InsertOrder
-- takes it (#1117); a delivery with the guest, the day needed and the delivery price (#1124). See
-- docs/operations/selling/order.md#a-guest-pays-first. Its payment is a row
-- of its own, and the order keeps no mark of it (#1367).
INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status, total,
                    guest_name, guest_phone, guest_address, delivery_price, needed_on, created_by,
                    created_at, updated_at)
SELECT gen_random_uuid(), @point_id, COALESCE(max(o.number), 0) + 1, @occurred_on, @type, 'guest', 'open',
       @total::numeric, sqlc.narg(guest_name), sqlc.narg(guest_phone),
       sqlc.narg(guest_address), sqlc.narg(delivery_price)::numeric, sqlc.narg(needed_on),
       sqlc.narg(created_by), @now, @now
FROM orders o WHERE o.point_id = @point_id AND o.occurred_on = @occurred_on
RETURNING id, number;

-- name: InsertGuestOrderLine :one
-- A line of a guest's order: the snapshots of the name, the category and the price, the total (#1117); the discount it
-- took, its name and the money taken off (#1118); the rate of its VAT, null when none is paid (#1321).
INSERT INTO order_lines (id, order_id, position, product_id, quantity, name, category_name, unit_price,
                         discount_id, discount_name, discount_amount, total, vat_rate, created_at)
VALUES (gen_random_uuid(), @order_id, @position, @product_id, @quantity::numeric, @name,
        @category_name, @unit_price::numeric, sqlc.narg(discount_id), sqlc.narg(discount_name),
        sqlc.narg(discount_amount)::numeric, @total::numeric, sqlc.narg(vat_rate)::numeric, @now)
RETURNING id;

-- name: GuestOrders :many
-- Guests' orders of the point, those of the ids, on site, to go or delivered, with who wrote each (#1117); a
-- delivery's guest, day needed and delivery price (#1124); how and when it was paid is its payment's (#1364).
SELECT o.id, o.number, o.occurred_on, o.type, o.status, t.method AS payment_method,
       t.occurred_on AS paid_on, t.created_at AS paid_at, COALESCE(o.total::text, '')::text AS total, COALESCE(u.display_name, '')::text AS created_by_name,
       o.created_at, COALESCE(o.comment, '')::text AS comment, o.completed_at, o.completed_on,
       COALESCE(o.guest_name, '')::text AS guest_name, COALESCE(o.guest_phone, '')::text AS guest_phone,
       COALESCE(o.guest_address, '')::text AS guest_address,
       COALESCE(o.delivery_price::text, '')::text AS delivery_price, o.needed_on, o.delivery_refunded_on
FROM orders o
JOIN order_transactions t ON t.order_id = o.id AND t.type = 'payment'
LEFT JOIN users u ON u.id = o.created_by
WHERE o.id = ANY(@ids::uuid[]) AND o.point_id = @point_id AND o.customer = 'guest' AND o.type IN ('on_site', 'takeaway', 'shipment');

-- name: GuestOrderLines :many
-- The lines of guests' orders, of each in their order, as they were snapshotted; refund rows left out (#1117).
-- from_stock is what the line takes of the product itself: all of it when the product is kept in stock, else
-- nothing; of a completed order what really left, by its sale movements. No column keeps it (#1370).
-- card_deleted is as in OrderLines.
SELECT l.order_id, l.id, l.position, l.product_id, COALESCE(l.name, '')::text AS name,
       COALESCE(l.category_name, '')::text AS category_name, p.base_unit, l.quantity::text AS quantity,
       COALESCE(l.unit_price::text, '')::text AS unit_price, COALESCE(l.total::text, '')::text AS total,
       l.discount_id, COALESCE(l.discount_name, '')::text AS discount_name,
       COALESCE(l.discount_amount::text, '')::text AS discount_amount,
       (l.quantity * (CASE WHEN o.status = 'completed'
            THEN EXISTS (SELECT 1 FROM stock_movements m
                WHERE m.order_id = o.id AND m.product_id = l.product_id AND m.type = 'sale')
            ELSE p.is_stored END)::int)::text AS from_stock,
       (p.deleted_at IS NOT NULL)::boolean AS card_deleted
FROM order_lines l
JOIN orders o ON o.id = l.order_id
JOIN products p ON p.id = l.product_id
WHERE l.order_id = ANY(@ids::uuid[]) AND NOT l.is_refund
ORDER BY l.order_id, l.position;

-- name: SaleDiscounts :many
-- The organisation's shown discounts, by name in any letter case: what the till chooses from (#1118). See
-- docs/operations/discounts/directory.md.
SELECT id, name, kind, value::text AS value
FROM discounts
WHERE org_id = $1 AND is_active
ORDER BY LOWER(name), id;

-- name: SaleDiscount :one
-- A discount of the organisation as a guest's order takes it (#1118).
SELECT id, name, kind, value::text AS value, is_active
FROM discounts
WHERE org_id = @org_id AND id = @id;

-- name: SaleTags :many
-- The organisation's shown tags, by name in any letter case: what the till chooses from (#1119). See
-- docs/operations/selling/tags.md.
SELECT id, name FROM tags WHERE org_id = $1 AND is_active ORDER BY LOWER(name), id;

-- name: SaleTag :one
-- A tag of the organisation as a guest's order takes it (#1119).
SELECT id, name, is_active FROM tags WHERE org_id = @org_id AND id = @id;

-- name: OrderTagsOf :many
-- The tags orders carry, of each by name in any letter case, as they are named now (#1119).
SELECT ot.order_id, t.id, t.name
FROM order_tags ot
JOIN tags t ON t.id = ot.tag_id
WHERE ot.order_id = ANY(@ids::uuid[])
ORDER BY ot.order_id, LOWER(t.name), t.id;

-- name: InsertOrderTag :exec
INSERT INTO order_tags (order_id, tag_id) VALUES (@order_id, @tag_id);

-- name: DeleteOrderTags :exec
DELETE FROM order_tags WHERE order_id = $1;

-- name: SetOrderComment :exec
UPDATE orders SET comment = sqlc.narg(comment), updated_at = @now WHERE id = @id;

-- name: LockGuestOrder :one
-- A guest's order of the point, on site or to go, locked until the transaction ends (#1119).
SELECT id, type, status, COALESCE(comment, '')::text AS comment
FROM orders
WHERE id = @id AND point_id = @point_id AND customer = 'guest' AND type IN ('on_site', 'takeaway')
FOR UPDATE;

-- name: MarkGuestOrderCompleted :exec
-- A guest's order completed on the point's day (#1120): its cost stands on it, its income stood on the day it was paid.
UPDATE orders SET status = 'completed', completed_at = @now, completed_on = @completed_on, updated_at = @now
WHERE id = @id;

-- name: SetGuestOrderType :exec
-- The type of a guest's order in progress, on site or to go (#1120).
UPDATE orders SET type = @type, updated_at = @now WHERE id = @id;

-- name: SaleOrdersInProgress :many
-- The guests' orders of a point written in Sales — on site, to go or delivered (#1124) — that are in progress, the oldest first: an earlier day before
-- all (#1121). See docs/web/sales.md#in-progress.
SELECT o.id FROM orders o
JOIN order_transactions t ON t.order_id = o.id AND t.type = 'payment'
WHERE o.point_id = $1 AND o.customer = 'guest' AND o.type IN ('on_site', 'takeaway', 'shipment') AND o.status = 'open'
ORDER BY o.occurred_on, o.created_at, o.number, o.id;

-- name: PointOrdersInProgress :many
-- The open orders of a point for other points, the oldest first (#1367). See docs/web/sales.md#in-progress.
SELECT id FROM orders
WHERE point_id = $1 AND type = 'shipment' AND customer = 'point' AND status = 'open'
ORDER BY occurred_on, created_at, number, id;

-- name: PointOrdersOfDay :many
-- The orders of a point for other points completed on the point's day, and those cancelled while open on it, the latest
-- first, of the number when given (#1367). Only an open one is cancelled, and nothing changes it after that, so
-- updated_at is when it was. One whose shipment has not ended is not among them yet (#1368). See
-- docs/web/sales.md#completed.
SELECT o.id FROM orders o
JOIN points p ON p.id = o.point_id
WHERE o.point_id = @point_id AND o.type = 'shipment' AND o.customer = 'point'
  AND (o.status = 'completed' AND o.completed_on = @day::date
       OR o.status = 'cancelled' AND (o.updated_at AT TIME ZONE p.timezone)::date = @day::date)
  AND NOT EXISTS (SELECT 1 FROM shipments s WHERE s.order_id = o.id AND s.status IN ('ready', 'on_the_way'))
  AND (sqlc.narg(number)::integer IS NULL OR o.number = sqlc.narg(number)::integer)
ORDER BY COALESCE(o.completed_at, o.updated_at) DESC, o.number DESC, o.id DESC;

-- name: SaleOrderRefunds :many
-- The refund rows of guests' orders, of each in the order they were made, with the reason, when and who made each: the
-- user the audit log records for the write that created the row (#1121); and the method the money was given back by, empty
-- when nothing was (#1364): of the transaction written with the row, at the same time, or, for a row older than the
-- transactions, of the one of its day. See docs/web/sales.md#an-order.
SELECT l.order_id, l.id, l.original_line_id, l.product_id, COALESCE(l.name, p.name)::text AS name, p.base_unit,
       l.quantity::text AS quantity, COALESCE(l.total::text, '')::text AS total,
       COALESCE(l.returned_to_stock, false)::boolean AS returned_to_stock, l.refunded_on,
       COALESCE(l.refund_reason, '')::text AS reason, l.created_at, COALESCE(w.name, '')::text AS refunded_by_name,
       COALESCE(m.method, '')::text AS method
FROM order_lines l
JOIN products p ON p.id = l.product_id
LEFT JOIN LATERAL (
    SELECT u.display_name AS name
    FROM audit_records r
    JOIN users u ON u.id = r.user_id
    WHERE r.target_id = l.order_id AND r.payload -> 'after' ? ('order_lines/' || l.id::text)
    ORDER BY r.occurred_at LIMIT 1
) w ON true
LEFT JOIN LATERAL (
    SELECT t.method
    FROM order_transactions t
    WHERE t.order_id = l.order_id AND t.type = 'refund' AND t.occurred_on = l.refunded_on
      AND (t.created_at = l.created_at OR l.total > 0)
    ORDER BY (t.created_at = l.created_at) DESC, t.created_at, t.id LIMIT 1
) m ON true
WHERE l.order_id = ANY(@ids::uuid[]) AND l.is_refund
ORDER BY l.order_id, l.created_at, l.id;

-- name: SalePointsOf :many
-- The organisation's points with their closing date, the order types a guest's order is written with and their time
-- zone (#1210), by name in any letter case (#1128); whether anything is left there: a shipment that leaves it and has not ended
-- (#1368), or a request of another point that waits for its answer (#1369). See docs/web/sales.md#sales.
SELECT id, name, closes_on, orders_on_site, orders_takeaway, orders_shipment, timezone,
       (EXISTS (SELECT 1 FROM shipments s WHERE s.point_id = points.id AND s.status IN ('ready', 'on_the_way'))
        OR EXISTS (SELECT 1 FROM requests r WHERE r.point_id = points.id AND r.customer = 'point'
                   AND (r.status = 'new' OR (r.status = 'accepted'
                        AND NOT EXISTS (SELECT 1 FROM orders o
                                        WHERE o.request_id = r.id AND o.status <> 'cancelled')))))::boolean
           AS anything_left
FROM points
WHERE org_id = $1
ORDER BY LOWER(name), id;

-- name: SaleOrdersOfDay :many
-- The guests' orders of a point written in Sales — on site, to go or delivered (#1124) — completed on the point's day, the latest first, of the number,
-- type, payment method and tag when given (#1122). One whose shipment has not ended is not among them yet (#1368). See
-- docs/web/sales.md#completed.
SELECT o.id FROM orders o
JOIN order_transactions t ON t.order_id = o.id AND t.type = 'payment'
WHERE o.point_id = @point_id AND o.customer = 'guest' AND o.type IN ('on_site', 'takeaway', 'shipment')
  AND o.status = 'completed' AND o.completed_on = @day
  AND NOT EXISTS (SELECT 1 FROM shipments s WHERE s.order_id = o.id AND s.status IN ('ready', 'on_the_way'))
  AND (sqlc.narg(number)::integer IS NULL OR o.number = sqlc.narg(number)::integer)
  AND (sqlc.narg(type)::text IS NULL OR o.type = sqlc.narg(type)::text)
  AND (sqlc.narg(payment)::text IS NULL OR t.method = sqlc.narg(payment)::text)
  AND (sqlc.narg(tag_id)::uuid IS NULL
       OR EXISTS (SELECT 1 FROM order_tags g WHERE g.order_id = o.id AND g.tag_id = sqlc.narg(tag_id)::uuid))
ORDER BY o.completed_at DESC, o.number DESC, o.id DESC;

-- name: SaleDayPaid :many
-- What the guests' orders of a point on site, to go or delivered (#1124) paid on the point's day, in progress or completed, by
-- method: their totals and how many, of the number, type, payment method and tag when given (#1122).
SELECT t.method AS payment_method, COALESCE(sum(t.amount), 0)::text AS total,
       count(*)::integer AS orders
FROM order_transactions t
JOIN orders o ON o.id = t.order_id
WHERE t.point_id = @point_id AND t.type = 'payment' AND t.occurred_on = @day AND o.customer = 'guest'
  AND o.type IN ('on_site', 'takeaway', 'shipment')
  AND (sqlc.narg(number)::integer IS NULL OR o.number = sqlc.narg(number)::integer)
  AND (sqlc.narg(type)::text IS NULL OR o.type = sqlc.narg(type)::text)
  AND (sqlc.narg(payment)::text IS NULL OR t.method = sqlc.narg(payment)::text)
  AND (sqlc.narg(tag_id)::uuid IS NULL
       OR EXISTS (SELECT 1 FROM order_tags g WHERE g.order_id = o.id AND g.tag_id = sqlc.narg(tag_id)::uuid))
GROUP BY t.method;

-- name: SaleDayRefunded :many
-- What refunds made on the point's day gave back of the guests' orders of a point on site, to go or delivered,
-- whatever day they were paid, by the method it was given back by (#1364), a delivery price too (#1124); of the
-- orders of the number, type, method they were paid by and tag when given (#1122).
SELECT r.method AS payment_method, (-sum(r.amount))::text AS total
FROM order_transactions r
JOIN orders o ON o.id = r.order_id
JOIN order_transactions t ON t.order_id = o.id AND t.type = 'payment'
WHERE r.point_id = @point_id AND r.type = 'refund' AND r.occurred_on = @day AND o.customer = 'guest'
  AND o.type IN ('on_site', 'takeaway', 'shipment')
  AND (sqlc.narg(number)::integer IS NULL OR o.number = sqlc.narg(number)::integer)
  AND (sqlc.narg(type)::text IS NULL OR o.type = sqlc.narg(type)::text)
  AND (sqlc.narg(payment)::text IS NULL OR t.method = sqlc.narg(payment)::text)
  AND (sqlc.narg(tag_id)::uuid IS NULL
       OR EXISTS (SELECT 1 FROM order_tags g WHERE g.order_id = o.id AND g.tag_id = sqlc.narg(tag_id)::uuid))
GROUP BY r.method;

-- name: LockGuestOrderAny :one
-- A guest's order of the point written in Sales — on site, to go or delivered — locked until the transaction ends
-- (#1124): what its tags and comment are changed on.
SELECT o.id, o.type, o.status, COALESCE(o.comment, '')::text AS comment
FROM orders o
WHERE o.id = @id AND o.point_id = @point_id AND o.customer = 'guest' AND o.type IN ('on_site', 'takeaway', 'shipment')
  AND EXISTS (SELECT 1 FROM order_transactions t WHERE t.order_id = o.id AND t.type = 'payment')
FOR UPDATE OF o;

-- name: InsertOrderTransaction :one
-- The money of a guest's order (#1364): a payment, zero or more, or a refund, below zero, by its method on the point's
-- day. A row is never changed or deleted. See docs/operations/selling/order-transactions.md.
INSERT INTO order_transactions (id, order_id, point_id, type, amount, method, occurred_on, created_by, created_at)
VALUES (gen_random_uuid(), @order_id, @point_id, @type, @amount::numeric, @method, @occurred_on, sqlc.narg(created_by),
        @now)
RETURNING id;

-- name: OrderPaidBy :one
-- The method a guest's order was paid by (#1364).
SELECT method FROM order_transactions WHERE order_id = $1 AND type = 'payment';
