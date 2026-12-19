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

-- name: MyEmployeeOrganisations :many
-- The active organisations where the user is an employee, with the names of their roles valid on
-- the day there (one row per role; a role name is null when they hold none that day).
SELECT o.id, o.name, e.id AS employee_id, r.name AS role_name
FROM employees e
JOIN organisations o ON o.id = e.org_id
LEFT JOIN employee_roles er ON er.employee_id = e.id
  AND er.starts_on <= @day AND (er.ends_on IS NULL OR er.ends_on >= @day)
LEFT JOIN roles r ON r.id = er.role_id
WHERE e.user_id = @user_id AND o.is_active
ORDER BY o.name, o.id, r.name;

-- name: SearchOrganisations :many
-- Every organisation of the platform whose name contains the search, active or not.
SELECT id, name, is_active
FROM organisations
WHERE @search::text = '' OR name ILIKE '%' || @search::text || '%' ESCAPE '\'
ORDER BY name, id;

-- name: HoldsOwnerOn :one
-- Whether the employee holds the organisation's Owner role on @day.
SELECT EXISTS (
    SELECT 1 FROM employee_roles er JOIN roles r ON r.id = er.role_id
    WHERE er.employee_id = @employee_id AND r.is_owner
      AND er.starts_on <= @day AND (er.ends_on IS NULL OR er.ends_on >= @day)
);
