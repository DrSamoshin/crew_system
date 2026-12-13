-- name: UserExists :one
SELECT EXISTS (SELECT 1 FROM users WHERE id = $1);

-- name: PlatformRoleID :one
-- A platform role of the product, by name: Base or Administrator.
SELECT id FROM roles WHERE level = 'platform' AND name = $1;

-- name: InsertPlatformAssignment :execrows
-- Gives a user a platform role; no row is written when they already hold it.
INSERT INTO platform_assignments (user_id, role_id, created_at)
VALUES ($1, $2, now())
ON CONFLICT DO NOTHING;

-- name: PlatformRoleHolders :one
-- How many users hold a platform role, by name.
SELECT count(*) FROM platform_assignments pa
JOIN roles r ON r.id = pa.role_id
WHERE r.level = 'platform' AND r.name = $1;
