-- name: UserExists :one
SELECT EXISTS (SELECT 1 FROM users WHERE id = $1);

-- name: InsertPlatformAssignment :one
-- Gives a user a platform role and returns the new row's id.
INSERT INTO platform_assignments (id, user_id, role_id, created_at)
VALUES (gen_random_uuid(), $1, $2, now())
RETURNING id;

-- name: PlatformRoleHolders :one
-- How many users hold a platform role, by name.
SELECT count(*) FROM platform_assignments pa
JOIN roles r ON r.id = pa.role_id
WHERE r.level = 'platform' AND r.name = $1;

-- name: LockPlatformRole :one
-- A platform role by name, locked until the transaction ends, so changes to who holds it run one
-- at a time.
SELECT id FROM roles WHERE level = 'platform' AND name = $1 FOR UPDATE;

-- name: PlatformRoleID :one
-- A platform role of the product, by name: Base or Administrator.
SELECT id FROM roles WHERE level = 'platform' AND name = $1;
