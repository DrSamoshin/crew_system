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
-- The lines of an order in their order, with each product's name and unit.
SELECT l.id, l.position, l.product_id, p.name, p.base_unit, l.quantity::text AS quantity,
       COALESCE(l.made_quantity::text, '')::text AS made_quantity
FROM order_lines l
JOIN products p ON p.id = l.product_id
WHERE l.order_id = $1
ORDER BY l.position;

-- name: SetOrderStatus :exec
UPDATE orders SET status = @status, updated_at = @now WHERE id = @id;

-- name: PointOrders :many
-- The orders to stock of a point, newest first, with who opened them; of one status when asked.
SELECT o.id, o.number, o.occurred_on, o.status, COALESCE(u.display_name, '')::text AS created_by_name,
       o.completed_at
FROM orders o
LEFT JOIN users u ON u.id = o.created_by
WHERE o.point_id = @point_id AND o.type = 'to_stock'
  AND (sqlc.narg(status)::text IS NULL OR o.status = sqlc.narg(status)::text)
ORDER BY o.occurred_on DESC, o.number DESC;

-- name: OrderMovements :many
-- What an order's movements moved, by product and type, its cancellations left out: the ingredients it
-- used and the products it made, at their amounts.
SELECT product_id, type, sum(quantity)::text AS quantity, sum(amount)::text AS amount
FROM stock_movements
WHERE order_id = $1 AND cancels_id IS NULL
GROUP BY product_id, type;

-- name: MakeableCard :one
-- A card of the organisation as an order to stock reads it: its name and unit, whether it is kept in
-- stock and whether it has a recipe.
SELECT p.id, p.name, p.base_unit, p.is_stored, p.is_active,
       (p.recipe_yield IS NOT NULL AND EXISTS (SELECT 1 FROM recipe_lines l WHERE l.product_id = p.id))::boolean
           AS has_recipe
FROM products p WHERE p.org_id = @org_id AND p.id = @id;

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
-- The movements of a completed order, its cancellations left out, in the order they were written.
SELECT id, product_id, type, quantity::text AS quantity, amount::text AS amount
FROM stock_movements
WHERE order_id = $1 AND cancels_id IS NULL
ORDER BY created_at, id;

-- name: OrderCancellation :one
-- When a completed order was cancelled and by whom: its first cancelling movement.
SELECT m.created_at, COALESCE(u.display_name, '')::text AS cancelled_by_name
FROM stock_movements m
LEFT JOIN users u ON u.id = m.user_id
WHERE m.order_id = $1 AND m.cancels_id IS NOT NULL
ORDER BY m.created_at, m.id
LIMIT 1;

-- name: ReturnToBatch :exec
-- Goods put back into a batch without making them an arrival: what a cancelled order took.
UPDATE stock_balances SET quantity = quantity + @quantity::numeric, updated_at = @now WHERE id = @id;
