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
WHERE point_id = @point_id AND product_id = @product_id AND last_in_at > '0001-01-02'
-- Ties go to the batch created last, as the walk keeps it (#779).
ORDER BY last_in_at DESC, created_at DESC, id DESC
LIMIT 1;

-- name: StockProduct :one
-- A card of the organisation as a supply reads it (#780): its name, unit and whether it is an
-- ingredient.
SELECT id, name, base_unit, is_stored
FROM products WHERE org_id = @org_id AND id = @id;

-- name: LockSupply :one
-- A supply — its movement — at the point, with its cancellation if any, locked until the transaction
-- ends.
SELECT m.id, m.product_id, m.quantity::text AS quantity, m.amount::text AS amount, m.occurred_on, m.created_at,
       m.user_id, c.created_at AS cancelled_at, c.user_id AS cancelled_by
FROM stock_movements m
LEFT JOIN stock_movements c ON c.cancels_id = m.id
WHERE m.id = @id AND m.point_id = @point_id AND m.type = 'supply'
FOR UPDATE OF m;

-- name: CountedSince :one
-- Whether the product was counted at the point since a supply: a count applied after it was entered,
-- for its day or later.
SELECT EXISTS (
  SELECT 1 FROM inventories i JOIN inventory_lines l ON l.inventory_id = i.id
  WHERE i.point_id = @point_id AND l.product_id = @product_id AND i.applied_at IS NOT NULL
    AND i.counted_on >= @day AND i.applied_at > @since
);

-- name: PreviousArrival :one
-- When goods last came at a price into the product's stock at the point, leaving out one movement and
-- whatever was cancelled: the arrival before a cancelled supply. A movement's price is read from its
-- amount: its quantity times the price, within what rounding the price to six decimals and the amount
-- to four can move it.
SELECT max(m.created_at)::timestamptz AS last_in
FROM stock_movements m
WHERE m.point_id = @point_id AND m.product_id = @product_id AND m.id <> @excluded AND m.quantity > 0
  AND m.type IN ('supply', 'opening', 'inventory', 'made', 'transfer_in')
  AND abs((m.quantity * sqlc.arg(unit_price)::numeric) - m.amount) <= (m.quantity * 0.0000005) + 0.00005
  AND NOT EXISTS (SELECT 1 FROM stock_movements c WHERE c.cancels_id = m.id);

-- name: SetBatchLastIn :exec
UPDATE stock_balances SET last_in_at = @last_in, updated_at = @now WHERE id = @id;

-- name: LatestArrival :one
-- The latest arrival of the product at the point, leaving out one movement and whatever was cancelled.
SELECT m.created_at, m.quantity::text AS quantity, m.amount::text AS amount
FROM stock_movements m
WHERE m.point_id = @point_id AND m.product_id = @product_id AND m.id <> @excluded AND m.quantity > 0
  AND m.type IN ('supply', 'opening', 'inventory', 'made', 'transfer_in')
  AND NOT EXISTS (SELECT 1 FROM stock_movements c WHERE c.cancels_id = m.id)
ORDER BY m.created_at DESC, m.id DESC
LIMIT 1;

-- name: SupplyCancelled :one
-- Whether a supply has a cancelling movement, read after its row is locked.
SELECT EXISTS (SELECT 1 FROM stock_movements WHERE cancels_id = @id);

-- name: BatchesOf :many
-- A product's batches at a point as the audit log records them.
SELECT id, unit_price::text AS unit_price, COALESCE(internal_price::text, '')::text AS internal_price,
       quantity::text AS quantity, last_in_at
FROM stock_balances
WHERE point_id = @point_id AND product_id = @product_id;

-- name: PointBalances :many
-- Each product with a batch at the point (#781): its card, what is on hand, its cost by batches and its
-- last price — the price of the batch of the latest arrival.
SELECT p.id, p.name, c.name AS category_name, p.base_unit, NOT p.is_active AS hidden,
       sum(b.quantity)::text AS on_hand, sum(b.quantity * b.unit_price)::text AS cost,
       COALESCE((SELECT l.unit_price FROM stock_balances l
                 WHERE l.point_id = @point_id AND l.product_id = p.id AND l.last_in_at > '0001-01-02'
                 ORDER BY l.last_in_at DESC, l.created_at DESC, l.id DESC LIMIT 1)::text, '')::text AS last_price
FROM stock_balances b
JOIN products p ON p.id = b.product_id
JOIN product_categories c ON c.id = p.category_id
WHERE b.point_id = @point_id
GROUP BY p.id, p.name, c.name, p.base_unit, p.is_active
ORDER BY LOWER(p.name), p.id;

-- name: StockProductCard :one
-- A card of the organisation as the stock of a point shows it, hidden or not.
SELECT p.id, p.name, c.name AS category_name, p.base_unit, NOT p.is_active AS hidden
FROM products p JOIN product_categories c ON c.id = p.category_id
WHERE p.org_id = @org_id AND p.id = @id;

-- name: ProductBatches :many
-- A product's batches at a point, oldest first, with since when each is there.
SELECT id, unit_price::text AS unit_price, COALESCE(internal_price::text, '')::text AS internal_price,
       quantity::text AS quantity, created_at, last_in_at
FROM stock_balances
WHERE point_id = @point_id AND product_id = @product_id
ORDER BY created_at, id;

-- name: ProductMovements :many
-- A product's movements at a point, newest first in the order they were entered, with who made each,
-- its document, and the cancellation of a supply.
SELECT m.id, m.type, m.quantity::text AS quantity, m.amount::text AS amount, m.occurred_on, m.created_at,
       m.user_id, COALESCE(u.display_name, '')::text AS user_name, m.inventory_id, m.order_id, m.cancels_id,
       c.created_at AS cancelled_at, c.user_id AS cancelled_by, COALESCE(cu.display_name, '')::text AS cancelled_by_name
FROM stock_movements m
LEFT JOIN users u ON u.id = m.user_id
LEFT JOIN stock_movements c ON c.cancels_id = m.id
LEFT JOIN users cu ON cu.id = c.user_id
WHERE m.point_id = @point_id AND m.product_id = @product_id
ORDER BY m.created_at DESC, m.id DESC;

-- name: BatchAtPoint :one
-- A batch at the point, with its product (#782).
SELECT id, product_id FROM stock_balances WHERE id = @id AND point_id = @point_id;

-- name: SetBatchPrice :exec
UPDATE stock_balances SET unit_price = @unit_price::numeric, updated_at = @now WHERE id = @id;

-- name: AbsorbBatch :exec
-- A batch takes another's quantity, keeping the later of the two arrivals.
UPDATE stock_balances
SET quantity = quantity + @quantity::numeric, last_in_at = GREATEST(last_in_at, @last_in), updated_at = @now
WHERE id = @id;
