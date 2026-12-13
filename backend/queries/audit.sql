-- name: InsertAuditRecord :exec
-- One record of one write operation, written in the operation's transaction.
INSERT INTO audit_records (id, occurred_at, org_id, user_id, action, target_type, target_id, payload)
VALUES (gen_random_uuid(), now(), $1, $2, $3, $4, $5, $6);
