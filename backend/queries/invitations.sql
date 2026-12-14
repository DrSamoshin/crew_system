-- name: EmployeeForInvitation :one
-- The employee of the organisation with whether a user is linked, locked until the transaction ends.
SELECT id, display_name, (user_id IS NOT NULL)::boolean AS linked, user_id
FROM employees WHERE org_id = @org_id AND id = @id FOR UPDATE;

-- name: InvitedEmployeeRoles :many
-- The employee's roles not ended by @day — valid that day or to come, as a later role's rights
-- reach the linked user on its first day — with the role's level.
SELECT er.id, er.role_id, r.level
FROM employee_roles er
JOIN roles r ON r.id = er.role_id
WHERE er.employee_id = @employee_id AND (er.ends_on IS NULL OR er.ends_on >= @day)
ORDER BY er.id;

-- name: InvitedRolePoints :many
SELECT point_id FROM employee_role_points WHERE employee_role_id = $1 ORDER BY point_id;

-- name: InsertInvitation :one
INSERT INTO invitations (id, employee_id, code, expires_at, created_by, created_at)
VALUES (gen_random_uuid(), @employee_id, @code, @expires_at, @created_by, @now)
RETURNING id;

-- name: EmployeeInvitationForUpdate :one
-- An invitation written for the employee, locked until the transaction ends.
SELECT id, expires_at, used_at, revoked_at
FROM invitations WHERE id = @id AND employee_id = @employee_id FOR UPDATE;

-- name: RevokeInvitation :exec
UPDATE invitations SET revoked_at = @now WHERE id = @id;

-- name: InvitationByCode :one
-- What an invitation's code leads to: the employee, their organisation and their link.
SELECT i.id, i.employee_id, i.expires_at, i.used_at, i.revoked_at,
       e.org_id, e.display_name, (e.user_id IS NOT NULL)::boolean AS linked,
       o.name AS org_name, o.is_active
FROM invitations i
JOIN employees e ON e.id = i.employee_id
JOIN organisations o ON o.id = e.org_id
WHERE i.code = $1;

-- name: InvitationByCodeForUpdate :one
-- The same, with the invitation and the employee locked until the transaction ends.
SELECT i.id, i.employee_id, i.expires_at, i.used_at, i.revoked_at,
       e.org_id, e.display_name, (e.user_id IS NOT NULL)::boolean AS linked,
       o.name AS org_name, o.is_active
FROM invitations i
JOIN employees e ON e.id = i.employee_id
JOIN organisations o ON o.id = e.org_id
WHERE i.code = $1
FOR UPDATE OF i, e;

-- name: UseInvitation :exec
UPDATE invitations SET used_at = @now WHERE id = @id;

-- name: SetEmployeeUser :exec
-- Links a user to the employee, or unlinks with null.
UPDATE employees SET user_id = sqlc.narg(user_id)::uuid, updated_at = @now WHERE id = @id;

-- name: OtherOwnersWithUser :one
-- How many employees of the organisation besides @employee_id have a linked user and hold Owner
-- from @day on with no end: stricter than HoldsOwner on purpose, so no day is left without one.
SELECT count(DISTINCT e.id)::bigint
FROM employees e
JOIN employee_roles er ON er.employee_id = e.id
JOIN roles r ON r.id = er.role_id
WHERE e.org_id = @org_id AND e.id <> @employee_id AND e.user_id IS NOT NULL AND r.is_owner
  AND er.starts_on <= @day AND er.ends_on IS NULL;

-- name: HoldsOwner :one
-- Whether the employee holds Owner on @day or from it on.
SELECT EXISTS (
    SELECT 1 FROM employee_roles er JOIN roles r ON r.id = er.role_id
    WHERE er.employee_id = @employee_id AND r.is_owner AND (er.ends_on IS NULL OR er.ends_on >= @day)
);
