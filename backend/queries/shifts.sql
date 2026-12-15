-- name: PointForShift :one
-- The point of the organisation with its timezone and closing date.
SELECT id, timezone, opens_on, closes_on FROM points WHERE org_id = @org_id AND id = @id;

-- name: EmployeeRolesOnDay :many
-- The employee's roles valid on @day, each with its hourly rate as text (empty for none) and
-- whether it reaches @point_id: an org role reaches every point, a point role its listed points.
SELECT er.role_id, r.name, r.level, COALESCE(er.hourly_rate::text, '')::text AS hourly_rate,
       (r.level = 'org' OR EXISTS (
         SELECT 1 FROM employee_role_points erp WHERE erp.employee_role_id = er.id AND erp.point_id = @point_id
       ))::boolean AS at_point
FROM employee_roles er
JOIN employees e ON e.id = er.employee_id
JOIN roles r ON r.id = er.role_id
WHERE e.org_id = @org_id AND er.employee_id = @employee_id
  AND er.starts_on <= @day AND (er.ends_on IS NULL OR er.ends_on >= @day)
ORDER BY r.name, er.role_id;

-- name: EmployeeInOrganisation :one
SELECT EXISTS (SELECT 1 FROM employees WHERE org_id = @org_id AND id = @id);

-- name: UpsertShift :one
-- The point's shift of the day, created with its first assignment; two managers assigning at once
-- get one row. Locked until the transaction ends.
INSERT INTO shifts (id, point_id, date, starts_at, ends_at, created_at, updated_at)
VALUES (gen_random_uuid(), @point_id, @date, @starts_at, @ends_at, @now, @now)
ON CONFLICT (point_id, date) DO UPDATE SET updated_at = shifts.updated_at
RETURNING id, (xmax = 0)::boolean AS created, starts_at, ends_at;

-- name: InsertShiftAssignment :one
INSERT INTO shift_assignments (id, shift_id, employee_id, role_id, planned_from, planned_to, created_by,
                               created_at, updated_at)
VALUES (gen_random_uuid(), @shift_id, @employee_id, @role_id, @planned_from, @planned_to, @created_by, @now, @now)
RETURNING id;

-- name: RecalculateShift :one
-- The shift's time from the earliest start to the latest end of its assignments.
UPDATE shifts SET
    starts_at = (SELECT min(sa.planned_from) FROM shift_assignments sa WHERE sa.shift_id = shifts.id),
    ends_at = (SELECT max(sa.planned_to) FROM shift_assignments sa WHERE sa.shift_id = shifts.id),
    updated_at = @now
WHERE shifts.id = @id
RETURNING starts_at, ends_at;

-- name: ShiftAssignmentForUpdate :one
-- An assignment at the point with its shift, both locked until the transaction ends.
SELECT a.id, a.shift_id, a.employee_id, a.role_id, a.planned_from, a.planned_to, s.date,
       s.starts_at AS shift_starts_at, s.ends_at AS shift_ends_at
FROM shift_assignments a
JOIN shifts s ON s.id = a.shift_id
WHERE a.id = @id AND s.point_id = @point_id
FOR UPDATE OF a, s;

-- name: DeleteShiftAssignment :exec
DELETE FROM shift_assignments WHERE id = $1;

-- name: ShiftAssignmentsLeft :one
SELECT count(*)::bigint FROM shift_assignments WHERE shift_id = $1;

-- name: DeleteShift :exec
DELETE FROM shifts WHERE id = $1;
