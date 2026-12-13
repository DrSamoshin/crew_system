-- name: UserByOAuthAccount :one
-- The user a provider's subject belongs to: (provider, subject) is the only identity key.
SELECT user_id FROM oauth_accounts WHERE provider = $1 AND subject = $2;

-- name: InsertUser :one
INSERT INTO users (id, display_name, email, created_at, updated_at)
VALUES (gen_random_uuid(), $1, $2, now(), now())
RETURNING id;

-- name: InsertOAuthAccount :one
INSERT INTO oauth_accounts (id, user_id, provider, subject, created_at)
VALUES (gen_random_uuid(), $1, $2, $3, now())
RETURNING id;

-- name: InsertSession :one
-- A session holds only the hash of its refresh token.
INSERT INTO sessions (id, user_id, refresh_hash, expires_at, created_at)
VALUES (gen_random_uuid(), $1, $2, $3, now())
RETURNING id;

-- name: RotateSession :one
-- Refresh: the new token's hash is written over the old one in the same row and the session
-- moves on; a used, expired or revoked token matches no row.
UPDATE sessions SET refresh_hash = @new_hash, expires_at = @expires_at
WHERE refresh_hash = @old_hash AND revoked_at IS NULL AND expires_at > @now
RETURNING id, user_id;

-- name: SessionToRevoke :one
-- The live session of a refresh token, locked until it is revoked: live as refresh counts it.
SELECT id, user_id FROM sessions
WHERE refresh_hash = @hash AND revoked_at IS NULL AND expires_at > @now
FOR UPDATE;

-- name: RevokeSession :exec
UPDATE sessions SET revoked_at = $2 WHERE id = $1;
