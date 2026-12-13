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

-- name: Administrators :many
-- The active users holding the Administrator platform role, by name. A deactivated user runs
-- nothing, so is no administrator.
SELECT u.id, u.display_name, u.email
FROM platform_assignments pa
JOIN roles r ON r.id = pa.role_id
JOIN users u ON u.id = pa.user_id
WHERE r.level = 'platform' AND r.name = 'Administrator' AND u.is_active
ORDER BY u.display_name, u.id;

-- name: OtherActiveAdministrators :one
-- How many active users other than the given one hold the Administrator platform role.
SELECT count(*)
FROM platform_assignments pa
JOIN roles r ON r.id = pa.role_id
JOIN users u ON u.id = pa.user_id
WHERE r.level = 'platform' AND r.name = 'Administrator' AND u.is_active AND u.id <> $1;

-- name: SearchUsers :many
-- Active users whose name or email contains the search, by name; at most 20.
SELECT id, display_name, email
FROM users
WHERE is_active
  AND (display_name ILIKE '%' || @search::text || '%' ESCAPE '\'
       OR email ILIKE '%' || @search::text || '%' ESCAPE '\')
ORDER BY display_name, id
LIMIT 20;

-- name: ActiveUser :one
-- A user who may be appointed: one that exists and is active.
SELECT id, display_name, email FROM users WHERE id = $1 AND is_active;

-- name: PlatformAssignment :one
-- The assignment of a platform role to a user, if they hold it.
SELECT id FROM platform_assignments WHERE user_id = $1 AND role_id = $2;

-- name: DeletePlatformAssignment :exec
DELETE FROM platform_assignments WHERE id = $1;
