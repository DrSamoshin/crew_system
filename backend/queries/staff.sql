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

-- name: PointsOfOrganisation :many
-- Which of the points given belong to the organisation.
SELECT id FROM points WHERE org_id = @org_id AND id = ANY(@ids::uuid[]);

-- name: InsertEmployeeRole :one
-- A role given to an employee from a day. Pay is text, null for none.
INSERT INTO employee_roles (id, employee_id, role_id, salary, hourly_rate, shift_rate, starts_on, ends_on,
                            created_by, created_at, updated_at)
VALUES (gen_random_uuid(), @employee_id, @role_id, (sqlc.narg(salary)::text)::numeric,
        (sqlc.narg(hourly_rate)::text)::numeric, (sqlc.narg(shift_rate)::text)::numeric, @starts_on,
        sqlc.narg(ends_on)::date, @created_by, @now, @now)
RETURNING id;

-- name: InsertEmployeeRolePoint :one
INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
VALUES (gen_random_uuid(), @employee_role_id, @point_id, @now)
RETURNING id;

-- name: InsertEmployeeRoleSchedule :one
-- A weekday of a salary's schedule; times are HH:MM.
INSERT INTO employee_role_schedules (id, employee_role_id, weekday, starts_at, ends_at, created_at)
VALUES (gen_random_uuid(), @employee_role_id, @weekday, (@starts_at::text)::time, (@ends_at::text)::time, @now)
RETURNING id;

-- name: EmployeeRolesForUpdate :many
-- The roles an employee of the organisation was ever given, or one of them, locked until the
-- transaction ends, with the role's name, level and whether it is Owner. Pay is text, empty for none.
SELECT er.id, er.role_id, r.name, r.level, r.is_owner, er.starts_on, er.ends_on,
       COALESCE(er.salary::text, '')::text AS salary,
       COALESCE(er.hourly_rate::text, '')::text AS hourly_rate,
       COALESCE(er.shift_rate::text, '')::text AS shift_rate
FROM employee_roles er
JOIN employees e ON e.id = er.employee_id
JOIN roles r ON r.id = er.role_id
WHERE e.org_id = @org_id AND er.employee_id = @employee_id
  AND (sqlc.narg(employee_role_id)::uuid IS NULL OR er.id = sqlc.narg(employee_role_id)::uuid)
ORDER BY er.starts_on, er.id
FOR UPDATE OF er;

-- name: EmployeeRolePointIDs :many
SELECT point_id FROM employee_role_points WHERE employee_role_id = $1 ORDER BY point_id;

-- name: EmployeeRoleScheduleDays :many
-- A salary's schedule, times as HH:MM.
SELECT weekday, to_char(starts_at, 'HH24:MI')::text AS starts_at, to_char(ends_at, 'HH24:MI')::text AS ends_at
FROM employee_role_schedules WHERE employee_role_id = $1 ORDER BY weekday;

-- name: SetEmployeeRoleEnd :exec
UPDATE employee_roles SET ends_on = @ends_on, updated_at = @now WHERE id = @id;

-- name: LockOrganisationStaff :one
-- The organisation, locked until the transaction ends, so its owners cannot all be ended at once.
SELECT id FROM organisations WHERE id = $1 FOR UPDATE;

-- name: OwnersWithUser :one
-- How many employees with a linked user hold Owner from @day on with no end.
SELECT count(DISTINCT e.id)::bigint
FROM employees e
JOIN employee_roles er ON er.employee_id = e.id
JOIN roles r ON r.id = er.role_id
WHERE e.org_id = @org_id AND e.user_id IS NOT NULL AND r.is_owner AND er.starts_on <= @day
  AND er.ends_on IS NULL;

-- name: DeleteEmployeeRolePoints :many
-- The points of a row starting after a dismissal day, removed with it.
DELETE FROM employee_role_points WHERE employee_role_id = $1 RETURNING id, point_id;

-- name: DeleteEmployeeRoleSchedules :many
-- The schedule of a row starting after a dismissal day, removed with it; times as HH:MM.
DELETE FROM employee_role_schedules WHERE employee_role_id = $1
RETURNING id, weekday, to_char(starts_at, 'HH24:MI')::text AS starts_at, to_char(ends_at, 'HH24:MI')::text AS ends_at;

-- name: DeleteEmployeeRole :exec
-- A row starting after a dismissal day: dismissing removes it.
DELETE FROM employee_roles WHERE id = $1;

-- name: EmployeeCardAccount :one
-- The employee of the organisation with the linked user's name and email, empty when none.
SELECT e.id, e.display_name, (e.user_id IS NOT NULL)::boolean AS linked,
       COALESCE(u.display_name, '')::text AS user_name, COALESCE(u.email, '')::text AS user_email
FROM employees e
LEFT JOIN users u ON u.id = e.user_id
WHERE e.org_id = @org_id AND e.id = @id;

-- name: EmployeeValidInvitation :one
-- The employee's invitation that is out: neither used nor revoked, and not expired at @now.
SELECT id, code, expires_at FROM invitations
WHERE employee_id = @employee_id AND used_at IS NULL AND revoked_at IS NULL AND expires_at > @now
ORDER BY created_at DESC, id
LIMIT 1;

-- name: EmployeeRoleRows :many
-- Every role ever given to the employee, with the role's name and level. Pay is text, empty for none.
SELECT er.id, er.role_id, r.name, r.level, er.starts_on, er.ends_on,
       COALESCE(er.salary::text, '')::text AS salary,
       COALESCE(er.hourly_rate::text, '')::text AS hourly_rate,
       COALESCE(er.shift_rate::text, '')::text AS shift_rate
FROM employee_roles er
JOIN roles r ON r.id = er.role_id
WHERE er.employee_id = @employee_id
ORDER BY er.starts_on, er.id;

-- name: EmployeeForDelete :one
-- The employee of the organisation with every column, locked until the transaction ends.
SELECT id, user_id, display_name, created_by, created_at, updated_at
FROM employees WHERE org_id = @org_id AND id = @id FOR UPDATE;

-- name: DeleteEmployeeInvitations :many
-- Every invitation of the employee, in any state; the code is a credential and is not returned.
DELETE FROM invitations WHERE employee_id = @employee_id
RETURNING id, expires_at, used_at, revoked_at, created_by, created_at;

-- name: DeleteEmployee :exec
DELETE FROM employees WHERE id = @id;
