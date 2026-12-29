-- name: LockStockLimit :one
-- The limits of a product at a point (#1016), locked until the transaction ends.
SELECT id, minimum::text AS minimum, up_to::text AS up_to
FROM stock_limits WHERE point_id = @point_id AND product_id = @product_id
FOR UPDATE;

-- name: InsertStockLimit :one
-- A row set by another request meanwhile is changed instead.
INSERT INTO stock_limits (id, point_id, product_id, minimum, up_to, created_at, updated_at)
VALUES (gen_random_uuid(), @point_id, @product_id, @minimum, @up_to, @now, @now)
ON CONFLICT (point_id, product_id)
DO UPDATE SET minimum = EXCLUDED.minimum, up_to = EXCLUDED.up_to, updated_at = EXCLUDED.updated_at
RETURNING id;

-- name: UpdateStockLimit :exec
UPDATE stock_limits SET minimum = @minimum, up_to = @up_to, updated_at = @now WHERE id = @id;

-- name: DeleteStockLimit :exec
DELETE FROM stock_limits WHERE id = @id;

-- name: PointStockLimits :many
-- The limits of every product at a point (#1017).
SELECT product_id, minimum::text AS minimum, up_to::text AS up_to
FROM stock_limits WHERE point_id = @point_id;
