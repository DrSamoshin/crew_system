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
