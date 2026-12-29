-- name: LockPointRestocks :exec
-- The lock of a point's restock requests (#1023): writers of them at one point run one at a time until the
-- transaction ends, so one waiting line of a product at a point holds. Every write that changes a line's
-- status or adds a line — asking, withdrawing, deciding, giving lines back — takes it first.
SELECT pg_advisory_xact_lock(hashtextextended('restocks:' || CAST(CAST(@point_id AS uuid) AS text), 0));

-- name: WaitingRestockLines :many
-- The waiting lines of a point, whichever request they are in.
SELECT l.id, l.restock_id, l.product_id, l.quantity::text AS quantity
FROM restock_lines l JOIN restocks r ON r.id = l.restock_id
WHERE r.point_id = @point_id AND l.status = 'waiting';

-- name: OpenRestock :one
-- The point's request still open for new lines: every line not withdrawn waits, and there is one; the latest
-- when there are several.
SELECT r.id, coalesce(r.comment, '')::text AS comment
FROM restocks r
WHERE r.point_id = @point_id
  AND EXISTS (SELECT 1 FROM restock_lines l WHERE l.restock_id = r.id AND l.status = 'waiting')
  AND NOT EXISTS (SELECT 1 FROM restock_lines l WHERE l.restock_id = r.id AND l.status NOT IN ('waiting', 'withdrawn'))
ORDER BY r.created_at DESC, r.id DESC
LIMIT 1;

-- name: InsertRestock :one
INSERT INTO restocks (id, point_id, comment, created_by, created_at, updated_at)
VALUES (gen_random_uuid(), @point_id, sqlc.narg(comment), @created_by, @now, @now)
RETURNING id;

-- name: SetRestockComment :exec
UPDATE restocks SET comment = sqlc.narg(comment), updated_at = @now WHERE id = @id;

-- name: InsertRestockLine :one
INSERT INTO restock_lines (id, restock_id, product_id, quantity, status, created_at, updated_at)
VALUES (gen_random_uuid(), @restock_id, @product_id, @quantity, 'waiting', @now, @now)
RETURNING id;

-- name: SetRestockLineQuantity :exec
UPDATE restock_lines SET quantity = @quantity, updated_at = @now WHERE id = @id;
