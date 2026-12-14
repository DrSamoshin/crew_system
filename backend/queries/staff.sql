-- name: OrgEmployees :many
-- Every employee of the organisation, by name, with whether a user is linked and whether an
-- invitation is out: neither used nor revoked, and not expired at @now.
SELECT e.id, e.display_name, (e.user_id IS NOT NULL)::boolean AS linked,
       EXISTS (
         SELECT 1 FROM invitations i
         WHERE i.employee_id = e.id AND i.used_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > @now
       )::boolean AS invited
FROM employees e
WHERE e.org_id = @org_id
  AND (sqlc.narg(employee_id)::uuid IS NULL OR e.id = sqlc.narg(employee_id)::uuid)
ORDER BY LOWER(e.display_name), e.id;

-- name: OrgEmployeeRoles :many
-- Every role ever given to employees of the organisation, with the role's name and level.
SELECT er.id, er.employee_id, er.role_id, r.name, r.level, er.starts_on, er.ends_on
FROM employee_roles er
JOIN employees e ON e.id = er.employee_id
JOIN roles r ON r.id = er.role_id
WHERE e.org_id = @org_id
ORDER BY er.starts_on, er.id;

-- name: OrgEmployeeRolePoints :many
-- The points every point role of the organisation's employees is given at.
SELECT erp.employee_role_id, erp.point_id
FROM employee_role_points erp
JOIN employee_roles er ON er.id = erp.employee_role_id
JOIN employees e ON e.id = er.employee_id
WHERE e.org_id = @org_id
ORDER BY erp.point_id;

-- name: InsertEmployee :one
INSERT INTO employees (id, org_id, display_name, created_by, created_at, updated_at)
VALUES (gen_random_uuid(), @org_id, @display_name, @created_by, @now, @now)
RETURNING id;

-- name: LockEmployee :one
-- The employee of the organisation, locked until the transaction ends.
SELECT id, display_name FROM employees WHERE org_id = @org_id AND id = @id FOR UPDATE;

-- name: RenameEmployee :exec
UPDATE employees SET display_name = @display_name, updated_at = @now WHERE id = @id;
