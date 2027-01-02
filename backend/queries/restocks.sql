-- name: LockPointRestocks :exec
-- The lock of a point's restock requests (#1023): writers of them at one point run one at a time until the
-- transaction ends, so one waiting line of a product at a point holds. Every write that changes a line's
-- status or adds a line — asking, withdrawing, deciding, giving lines back — takes it first.
SELECT pg_advisory_xact_lock(hashtextextended('restocks:' || CAST(CAST(@point_id AS uuid) AS text), 0));

-- name: WaitingRestockLines :many
-- The waiting lines of a point, whichever request they are in, the earliest first: of two waiting lines of one
-- product (one given back next to one asked again), the later by created_at comes last, always the same one.
SELECT l.id, l.restock_id, l.product_id, l.quantity::text AS quantity
FROM restock_lines l JOIN restocks r ON r.id = l.restock_id
WHERE r.point_id = @point_id AND l.status = 'waiting'
ORDER BY l.created_at, l.id;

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

-- name: PointRestockLines :many
-- The lines a point asked for (#1024): the open ones — waiting, requested, ordered — or, when asked for,
-- those received, declined and withdrawn; the latest first. Each with its card, its request's comment, who
-- asked, and for a line requested from a point that request with its order — the live one, else the latest —
-- and that order's latest shipment, as the point's requests read them.
SELECT l.id, l.restock_id, l.product_id, p.name AS product_name, p.base_unit, l.quantity::text AS quantity,
       COALESCE(l.decided_quantity::text, '')::text AS decided_quantity, l.status,
       COALESCE(l.reason, '')::text AS reason, COALESCE(r.comment, '')::text AS comment,
       r.created_by, u.display_name AS created_by_name, l.created_at, l.decided_at,
       l.request_id, COALESCE(rp.name, '')::text AS request_point_name, COALESCE(q.status, '')::text AS request_status,
       COALESCE(lo.status, '')::text AS order_status, COALESCE(ls.status, '')::text AS shipment_status,
       COALESCE((SELECT sum(m.quantity) FROM stock_movements m
                 WHERE m.restock_line_id = l.id AND m.type = 'supply'
                   AND NOT EXISTS (SELECT 1 FROM stock_movements x WHERE x.cancels_id = m.id)), 0)::text AS came
FROM restock_lines l
JOIN restocks r ON r.id = l.restock_id
JOIN products p ON p.id = l.product_id
JOIN users u ON u.id = r.created_by
LEFT JOIN requests q ON q.id = l.request_id
LEFT JOIN points rp ON rp.id = q.point_id
LEFT JOIN LATERAL (SELECT o.id, o.status FROM orders o WHERE o.request_id = q.id
                   ORDER BY (o.status <> 'cancelled') DESC, o.created_at DESC, o.id LIMIT 1) lo ON true
LEFT JOIN LATERAL (SELECT s.id, s.status FROM shipments s WHERE s.order_id = lo.id
                   ORDER BY s.created_at DESC, (s.status IN ('ready', 'on_the_way')) DESC, s.id DESC LIMIT 1) ls ON true
WHERE r.point_id = @point_id
  AND (l.status IN ('received', 'declined', 'withdrawn')) = @closed::boolean
ORDER BY l.created_at DESC, l.id DESC;

-- name: LockRestockLine :one
-- A line of a point's restock requests, locked until the transaction ends.
SELECT l.id, l.restock_id, l.product_id, l.quantity::text AS quantity, l.status
FROM restock_lines l JOIN restocks r ON r.id = l.restock_id
WHERE l.id = @id AND r.point_id = @point_id
FOR UPDATE OF l;

-- name: SetRestockLineStatus :exec
UPDATE restock_lines SET status = @status, updated_at = @now WHERE id = @id;

-- name: ComingAtPoint :many
-- What is coming to a point (#1025), line by line: a waiting line its quantity, a requested one what was
-- requested from the point it names, an ordered one what was ordered less what came by it — its supplies,
-- less the cancelled ones.
SELECT l.product_id, l.status, COALESCE(rp.name, '')::text AS point_name,
       (CASE WHEN l.status = 'waiting' THEN l.quantity
             ELSE l.decided_quantity - COALESCE(came.quantity, 0) END)::text AS quantity
FROM restock_lines l
JOIN restocks r ON r.id = l.restock_id
LEFT JOIN requests q ON q.id = l.request_id
LEFT JOIN points rp ON rp.id = q.point_id
LEFT JOIN LATERAL (SELECT sum(m.quantity) AS quantity FROM stock_movements m
                   WHERE m.restock_line_id = l.id AND m.type = 'supply'
                     AND NOT EXISTS (SELECT 1 FROM stock_movements c WHERE c.cancels_id = m.id)) came ON true
WHERE r.point_id = @point_id AND l.status IN ('waiting', 'requested', 'ordered');

-- name: PurchasingLines :many
-- The restock lines of the given points in the given statuses, as Purchasing reads them (#1026): each with
-- its point, product, who asked and when, what was asked and decided, what came by an ordered line — its
-- supplies, less the cancelled ones —, for a requested line its request with how far it has got — its order,
-- the live one else the latest, and that order's latest shipment —, and the reason; the line changed last
-- first, which for a received or declined one is when it closed.
SELECT l.id, l.restock_id, r.point_id, pt.name AS point_name, l.product_id, p.name AS product_name,
       COALESCE(c.name, '')::text AS category_name, p.base_unit, l.quantity::text AS quantity,
       COALESCE(l.decided_quantity::text, '')::text AS decided_quantity, l.status,
       COALESCE(l.reason, '')::text AS reason, u.display_name AS asked_by_name, l.created_at, l.decided_at,
       COALESCE(rp.name, '')::text AS request_point_name, COALESCE(q.status, '')::text AS request_status,
       COALESCE(lo.status, '')::text AS order_status, COALESCE(ls.status, '')::text AS shipment_status,
       COALESCE(came.quantity, 0)::text AS came
FROM restock_lines l
JOIN restocks r ON r.id = l.restock_id
JOIN points pt ON pt.id = r.point_id
JOIN products p ON p.id = l.product_id
LEFT JOIN product_categories c ON c.id = p.category_id
JOIN users u ON u.id = r.created_by
LEFT JOIN requests q ON q.id = l.request_id
LEFT JOIN points rp ON rp.id = q.point_id
LEFT JOIN LATERAL (SELECT o.id, o.status FROM orders o WHERE o.request_id = q.id
                   ORDER BY (o.status <> 'cancelled') DESC, o.created_at DESC, o.id LIMIT 1) lo ON true
LEFT JOIN LATERAL (SELECT s.id, s.status FROM shipments s WHERE s.order_id = lo.id
                   ORDER BY s.created_at DESC, (s.status IN ('ready', 'on_the_way')) DESC, s.id DESC LIMIT 1) ls ON true
LEFT JOIN LATERAL (SELECT sum(m.quantity) AS quantity FROM stock_movements m
                   WHERE m.restock_line_id = l.id AND m.type = 'supply'
                     AND NOT EXISTS (SELECT 1 FROM stock_movements x WHERE x.cancels_id = m.id)) came ON true
WHERE r.point_id = ANY(@point_ids::uuid[]) AND l.status = ANY(@statuses::text[])
ORDER BY l.updated_at DESC, l.id DESC;

-- name: RestockLineInOrg :one
-- A restock line of the organisation with its point, what was asked and decided, and what came by it — its
-- supplies, less the cancelled ones (#1027).
SELECT l.id, l.restock_id, r.point_id, l.product_id, l.quantity::text AS quantity,
       COALESCE(l.decided_quantity::text, '')::text AS decided_quantity, l.status, COALESCE(l.reason, '')::text AS reason,
       l.decided_by, l.decided_at,
       COALESCE((SELECT sum(m.quantity) FROM stock_movements m
                 WHERE m.restock_line_id = l.id AND m.type = 'supply'
                   AND NOT EXISTS (SELECT 1 FROM stock_movements x WHERE x.cancels_id = m.id)), 0)::text AS came
FROM restock_lines l
JOIN restocks r ON r.id = l.restock_id
JOIN points p ON p.id = r.point_id
WHERE l.id = @id AND p.org_id = @org_id;

-- name: LockRestockLineRow :exec
-- A restock line locked until the transaction ends.
SELECT id FROM restock_lines WHERE id = @id FOR UPDATE;

-- name: DecideRestockLine :exec
-- A line's decision: its status, what was decided, and who decided and when, all null again when it waits
-- once more; a reason given replaces the line's, none keeps it — why a request came back stays.
UPDATE restock_lines
SET status = @status, decided_quantity = sqlc.narg(decided_quantity), reason = COALESCE(sqlc.narg(reason), reason),
    decided_by = sqlc.narg(decided_by), decided_at = sqlc.narg(decided_at), updated_at = @now
WHERE id = @id;

-- name: SetRestockLineRequest :exec
-- The request a line was requested by (#1028).
UPDATE restock_lines SET request_id = @request_id, updated_at = @now WHERE id = @id;

-- name: RequestedRestockLines :many
-- The lines a request was made from that are still requested, with their point (#1029).
SELECT l.id, r.point_id, COALESCE(l.decided_quantity::text, '')::text AS decided_quantity, l.decided_by,
       l.decided_at, COALESCE(l.reason, '')::text AS reason
FROM restock_lines l JOIN restocks r ON r.id = l.restock_id
WHERE l.request_id = @request_id AND l.status = 'requested'
ORDER BY l.id;

-- name: RequestHasRestockLines :one
-- Whether a request was made from restock lines (#1029).
SELECT EXISTS (SELECT 1 FROM restock_lines WHERE request_id = @request_id)::boolean;

-- name: GiveBackRestockLine :exec
-- A line whose request was declined or cancelled, or whose order was refunded whole without having been received,
-- waits again, without a request, with the reason (#1029, #1409).
UPDATE restock_lines
SET status = 'waiting', decided_quantity = NULL, request_id = NULL, decided_by = NULL, decided_at = NULL,
    reason = sqlc.narg(reason), updated_at = @now
WHERE id = @id;

-- name: SetRestockLineReceived :exec
-- A requested line whose shipment was received: received, keeping its request (#1029).
UPDATE restock_lines SET status = 'received', updated_at = @now WHERE id = @id;

-- name: OrderRequestID :one
-- The request an order was opened for; null when none.
SELECT request_id FROM orders WHERE id = @id;

-- name: SetRestockLineStatusOnly :exec
-- A line's status alone: received by a supply, or ordered again when that supply is cancelled (#1030).
UPDATE restock_lines SET status = @status, updated_at = @now WHERE id = @id;

-- name: RestockLineStatus :one
-- A line's status, read after its row is locked (#1030).
SELECT status FROM restock_lines WHERE id = @id;
