-- name: InsertRegistrationInvitation :one
INSERT INTO registration_invitations (id, code, expires_at, created_by, created_at)
VALUES (gen_random_uuid(), $1, $2, $3, $4)
RETURNING id, code, expires_at, used_at, revoked_at, org_id, created_by, created_at;

-- name: ListRegistrationInvitations :many
-- Every registration invitation, newest first, with the organisation a used one created.
SELECT ri.id, ri.code, ri.expires_at, ri.used_at, ri.revoked_at, ri.org_id, ri.created_by,
       ri.created_at, o.name AS org_name
FROM registration_invitations ri
LEFT JOIN organisations o ON o.id = ri.org_id
ORDER BY ri.created_at DESC, ri.id;

-- name: RegistrationInvitationForUpdate :one
SELECT id, code, expires_at, used_at, revoked_at, org_id, created_by, created_at
FROM registration_invitations WHERE id = $1 FOR UPDATE;

-- name: RevokeRegistrationInvitation :exec
UPDATE registration_invitations SET revoked_at = $2 WHERE id = $1;
