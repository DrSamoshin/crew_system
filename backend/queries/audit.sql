-- name: InsertAuditRecord :exec
-- One record of one write operation, written in the operation's transaction.
INSERT INTO audit_records (id, occurred_at, org_id, user_id, action, target_type, target_id, payload)
VALUES (gen_random_uuid(), now(), $1, $2, $3, $4, $5, $6);

-- name: AuditRecords :many
-- The records matching every filter given, newest first. A null filter matches everything; the
-- period is from (inclusive) to (exclusive).
SELECT id, occurred_at, org_id, user_id, action, target_type, target_id, payload
FROM audit_records
WHERE (sqlc.narg(org_id)::uuid IS NULL OR org_id = sqlc.narg(org_id)::uuid)
  AND (sqlc.narg(user_id)::uuid IS NULL OR user_id = sqlc.narg(user_id)::uuid)
  AND (sqlc.narg(action)::text IS NULL OR action = sqlc.narg(action)::text)
  AND (sqlc.narg(target_type)::text IS NULL OR target_type = sqlc.narg(target_type)::text)
  AND (sqlc.narg(target_id)::uuid IS NULL OR target_id = sqlc.narg(target_id)::uuid)
  AND (sqlc.narg(period_from)::timestamptz IS NULL OR occurred_at >= sqlc.narg(period_from)::timestamptz)
  AND (sqlc.narg(period_to)::timestamptz IS NULL OR occurred_at < sqlc.narg(period_to)::timestamptz)
ORDER BY occurred_at DESC, id DESC
LIMIT sqlc.arg(row_limit);
