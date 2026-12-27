-- What whoever works with a point's stock reads without catalog.view or points.view (#778).
-- See docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.

-- name: StockPoints :many
-- The organisation's points with their timezone, closing date and whether they work with "to stock",
-- by name in any letter case.
SELECT id, name, timezone, closes_on, orders_to_stock
FROM points
WHERE org_id = @org_id
ORDER BY LOWER(name), id;

-- name: StockCards :many
-- The organisation's shown ingredients: what can be in stock, with its category and unit, by name in
-- any letter case.
SELECT p.id, p.name, c.name AS category_name, p.base_unit
FROM products p
JOIN product_categories c ON c.id = p.category_id
WHERE p.org_id = @org_id AND p.is_stored AND p.is_active
ORDER BY LOWER(p.name), p.id;

-- name: InsertStockMovement :one
-- A movement, append-only (#777): every change to a balance writes one. See
-- docs/operations/stock/stock-movements.md.
INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, user_id, inventory_id,
                             cancels_id, occurred_on, created_at)
VALUES (gen_random_uuid(), @point_id, @product_id, @type, @quantity::numeric, @amount::numeric,
        sqlc.narg(user_id)::uuid, sqlc.narg(inventory_id)::uuid, sqlc.narg(cancels_id)::uuid, @occurred_on,
        @now)
RETURNING id;

-- name: LockBatches :many
-- A product's batches at a point, oldest first by when they were created — the FIFO order — locked
-- until the transaction ends (#779). See docs/operations/stock/stock-balances.md.
SELECT id, unit_price::text AS unit_price, COALESCE(internal_price::text, '')::text AS internal_price,
       quantity::text AS quantity, last_in_at
FROM stock_balances
WHERE point_id = @point_id AND product_id = @product_id
ORDER BY created_at, id
FOR UPDATE;

-- name: InsertBatch :one
INSERT INTO stock_balances (id, point_id, product_id, unit_price, internal_price, quantity, last_in_at,
                            created_at, updated_at)
VALUES (gen_random_uuid(), @point_id, @product_id, @unit_price::numeric, sqlc.narg(internal_price)::numeric,
        @quantity::numeric, @now, @now, @now)
-- Two first arrivals, or two first deductions, at once: the second tops up the batch the first made.
ON CONFLICT (point_id, product_id, unit_price, internal_price)
DO UPDATE SET quantity = stock_balances.quantity + EXCLUDED.quantity, last_in_at = EXCLUDED.last_in_at,
              updated_at = EXCLUDED.updated_at
RETURNING id;

-- name: TopUpBatch :exec
-- Goods come into a batch: one statement adds them and marks the arrival.
UPDATE stock_balances
SET quantity = quantity + @quantity::numeric, last_in_at = @now, updated_at = @now
WHERE id = @id;

-- name: RepriceBatch :exec
-- A supply into a negative batch: it pays the debt at its own price, and the batch takes that price.
UPDATE stock_balances
SET unit_price = @unit_price::numeric, internal_price = sqlc.narg(internal_price)::numeric,
    quantity = quantity + @quantity::numeric, last_in_at = @now, updated_at = @now
WHERE id = @id;

-- name: TakeFromBatch :exec
-- Goods leave a batch: one statement takes them.
UPDATE stock_balances SET quantity = quantity - @quantity::numeric, updated_at = @now WHERE id = @id;

-- name: DeleteBatch :exec
DELETE FROM stock_balances WHERE id = $1;

-- name: LastCountDay :one
-- The day of the product's last applied count at the point; null when it was never counted there.
SELECT max(i.counted_on)::date AS counted_on
FROM inventories i
JOIN inventory_lines l ON l.inventory_id = i.id
WHERE i.point_id = @point_id AND l.product_id = @product_id AND i.applied_at IS NOT NULL;

-- name: StockLastPrice :one
-- The last price of a product at a point: the unit price of the batch goods last came into.
SELECT unit_price::text AS unit_price
FROM stock_balances
WHERE point_id = @point_id AND product_id = @product_id
-- Ties go to the batch created last, as the walk keeps it (#779).
ORDER BY last_in_at DESC, created_at DESC, id DESC
LIMIT 1;
