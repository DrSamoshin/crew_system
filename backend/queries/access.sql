-- name: PlatformRightsOfUser :many
-- The rights of every platform role the user holds.
SELECT DISTINCT rr."right"
FROM platform_assignments pa
JOIN role_rights rr ON rr.role_id = pa.role_id
WHERE pa.user_id = $1;

-- name: OrganisationActive :one
SELECT is_active FROM organisations WHERE id = $1;

-- name: EmployeeOfUser :one
-- The user's employee in an organisation, if they are one.
SELECT id FROM employees WHERE org_id = $1 AND user_id = $2;

-- name: ValidEmployeeRights :many
-- The rights of the employee's roles valid on a day, each with the role's level and, for a point
-- role, every point it is held at (one row per point).
SELECT r.level, rr."right", erp.point_id
FROM employee_roles er
JOIN roles r ON r.id = er.role_id
JOIN role_rights rr ON rr.role_id = r.id
LEFT JOIN employee_role_points erp ON erp.employee_role_id = er.id
WHERE er.employee_id = @employee_id
  AND r.org_id = @org_id
  AND er.starts_on <= @day
  AND (er.ends_on IS NULL OR er.ends_on >= @day);
