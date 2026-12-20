-- name: PointForShift :one
-- The point of the organisation with its name, timezone and closing date.
SELECT id, name, timezone, opens_on, closes_on FROM points WHERE org_id = @org_id AND id = @id;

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

-- name: AssignmentForTimes :one
-- An assignment at the point with its status and its shift, both locked until the transaction ends.
SELECT a.id, a.shift_id, a.employee_id, a.role_id, a.planned_from, a.planned_to, a.status, s.date,
       s.starts_at AS shift_starts_at, s.ends_at AS shift_ends_at
FROM shift_assignments a
JOIN shifts s ON s.id = a.shift_id
WHERE a.id = @id AND s.point_id = @point_id
FOR UPDATE OF a, s;

-- name: ChangeAssignmentTimes :exec
UPDATE shift_assignments SET planned_from = @planned_from, planned_to = @planned_to, updated_at = @now
WHERE id = @id;

-- name: DeleteShiftAssignment :exec
DELETE FROM shift_assignments WHERE id = $1;

-- name: ShiftAssignmentsLeft :one
SELECT count(*)::bigint FROM shift_assignments WHERE shift_id = $1;

-- name: DeleteShift :exec
DELETE FROM shifts WHERE id = $1;

-- name: OverlappingAssignment :one
-- The employee's first assignment, at any point, whose planned time meets [@planned_from,
-- @planned_to); missed ones count. With its point's name and timezone, and the shift's date. An
-- assignment whose times change leaves itself out (@except_id).
SELECT a.id, s.date, p.name AS point_name, p.timezone, a.planned_from, a.planned_to
FROM shift_assignments a
JOIN shifts s ON s.id = a.shift_id
JOIN points p ON p.id = s.point_id
WHERE a.employee_id = @employee_id AND a.planned_from < @planned_to AND a.planned_to > @planned_from
  AND (sqlc.narg(except_id)::uuid IS NULL OR a.id <> sqlc.narg(except_id)::uuid)
ORDER BY a.planned_from, a.id
LIMIT 1;

-- name: SalaryHoursAround :many
-- The schedule days of the employee's salaried rows valid on @day or on @day_before, with the
-- row's period and the role's name; times as HH:MM.
SELECT r.name, er.starts_on, er.ends_on, ers.weekday,
       to_char(ers.starts_at, 'HH24:MI')::text AS starts_at, to_char(ers.ends_at, 'HH24:MI')::text AS ends_at
FROM employee_roles er
JOIN roles r ON r.id = er.role_id
JOIN employee_role_schedules ers ON ers.employee_role_id = er.id
WHERE er.employee_id = @employee_id AND er.salary IS NOT NULL
  AND er.starts_on <= @day AND (er.ends_on IS NULL OR er.ends_on >= @day_before)
ORDER BY er.starts_on, ers.weekday;

-- name: AssignmentForRecord :one
-- An assignment at the point with what happened and its shift's date, locked until the transaction
-- ends.
SELECT a.id, a.employee_id, a.role_id, a.planned_from, a.planned_to, a.actual_from, a.actual_to, a.status,
       a.late, a.left_early, s.date
FROM shift_assignments a
JOIN shifts s ON s.id = a.shift_id
WHERE a.id = @id AND s.point_id = @point_id
FOR UPDATE OF a;

-- name: RecordAssignment :exec
UPDATE shift_assignments SET actual_from = sqlc.narg(actual_from)::timestamptz,
    actual_to = sqlc.narg(actual_to)::timestamptz, status = @status, late = @late, left_early = @left_early,
    updated_at = @now
WHERE id = @id;

-- name: WeekShifts :many
-- The point's shifts dated in [@first, @last].
SELECT id, date, starts_at, ends_at FROM shifts
WHERE point_id = @point_id AND date BETWEEN @first AND @last
ORDER BY date;

-- name: WeekAssignments :many
-- The assignments of the point's shifts dated in [@first, @last], with the role's name and the
-- pay — hourly rate, rate per shift, salary — of the employee's row of that role in force on the
-- shift's date, as text (empty for none). Rows of one employee and role never overlap (an EXCLUDE on employee_roles), so at most one
-- is in force.
SELECT a.id, s.date, a.employee_id, a.role_id, r.name AS role_name, a.planned_from, a.planned_to,
       a.actual_from, a.actual_to, a.status, a.late, a.left_early,
       COALESCE(inforce.hourly_rate::text, '')::text AS hourly_rate,
       COALESCE(inforce.shift_rate::text, '')::text AS shift_rate,
       COALESCE(inforce.salary::text, '')::text AS salary
FROM shift_assignments a
JOIN shifts s ON s.id = a.shift_id
JOIN roles r ON r.id = a.role_id
LEFT JOIN LATERAL (
    SELECT er.hourly_rate, er.shift_rate, er.salary FROM employee_roles er
    WHERE er.employee_id = a.employee_id AND er.role_id = a.role_id
      AND er.starts_on <= s.date AND (er.ends_on IS NULL OR er.ends_on >= s.date)
    LIMIT 1
) inforce ON true
WHERE s.point_id = @point_id AND s.date BETWEEN @first AND @last
ORDER BY s.date, a.planned_from, a.id;

-- name: WeekRoleRows :many
-- The organisation's employees' role rows valid on a day of [@first, @last] that reach @point_id —
-- a point role listing it, or an org role — whatever their pay, with their periods and pay as text
-- (empty for none). The rows of the grid with the shifts_every_pay feature.
SELECT e.id AS employee_id, e.display_name, r.id AS role_id, r.name AS role_name, er.starts_on, er.ends_on,
       COALESCE(er.salary::text, '')::text AS salary,
       COALESCE(er.hourly_rate::text, '')::text AS hourly_rate,
       COALESCE(er.shift_rate::text, '')::text AS shift_rate
FROM employees e
JOIN employee_roles er ON er.employee_id = e.id
JOIN roles r ON r.id = er.role_id
WHERE e.org_id = @org_id
  AND er.starts_on <= @last AND (er.ends_on IS NULL OR er.ends_on >= @first)
  AND (r.level = 'org' OR EXISTS (
    SELECT 1 FROM employee_role_points erp WHERE erp.employee_role_id = er.id AND erp.point_id = @point_id
  ))
ORDER BY e.display_name, e.id, r.name, r.id, er.starts_on;

-- name: LastAssignmentsBefore :many
-- Each employee's latest planned start at @point_id under each role on a date before @first: with
-- the week's own assignments, what the role to suggest for a day is chosen from.
SELECT DISTINCT ON (a.employee_id, a.role_id) a.employee_id, a.role_id, a.planned_from
FROM shift_assignments a
JOIN shifts s ON s.id = a.shift_id
WHERE s.point_id = @point_id AND s.date < @first
ORDER BY a.employee_id, a.role_id, a.planned_from DESC;

-- name: WeekEmployees :many
-- The organisation's employees holding, on a day of [@first, @last], a role with an hourly rate at
-- @point_id: a point role listing it, or an org role. One row per employee and role, with the
-- hourly rate of the latest of those rows as text.
SELECT e.id, e.display_name, r.id AS role_id, r.name AS role_name,
       (array_agg(er.hourly_rate::text ORDER BY er.starts_on DESC))[1]::text AS hourly_rate
FROM employees e
JOIN employee_roles er ON er.employee_id = e.id
JOIN roles r ON r.id = er.role_id
WHERE e.org_id = @org_id AND er.hourly_rate IS NOT NULL
  AND er.starts_on <= @last AND (er.ends_on IS NULL OR er.ends_on >= @first)
  AND (r.level = 'org' OR EXISTS (
    SELECT 1 FROM employee_role_points erp WHERE erp.employee_role_id = er.id AND erp.point_id = @point_id
  ))
GROUP BY e.id, e.display_name, r.id, r.name
ORDER BY e.display_name, e.id, r.name, r.id;

-- name: AssignmentsInTheWay :many
-- The organisation's assignments dated from @first (to @last when given), narrowed to an employee,
-- a role, a point and a status when given; with the point's name and timezone and the employee's
-- name. A change they would no longer be valid under is refused naming them.
SELECT a.id, a.role_id, s.date, p.id AS point_id, p.name AS point_name, p.timezone, a.planned_from,
       a.planned_to, e.display_name AS employee_name
FROM shift_assignments a
JOIN shifts s ON s.id = a.shift_id
JOIN points p ON p.id = s.point_id
JOIN employees e ON e.id = a.employee_id
WHERE p.org_id = @org_id
  AND (sqlc.narg(employee_id)::uuid IS NULL OR a.employee_id = sqlc.narg(employee_id)::uuid)
  AND (sqlc.narg(role_id)::uuid IS NULL OR a.role_id = sqlc.narg(role_id)::uuid)
  AND (sqlc.narg(point_id)::uuid IS NULL OR s.point_id = sqlc.narg(point_id)::uuid)
  AND (sqlc.narg(status)::text IS NULL OR a.status = sqlc.narg(status)::text)
  AND s.date >= @first AND (sqlc.narg(last)::date IS NULL OR s.date <= sqlc.narg(last)::date)
ORDER BY s.date, a.planned_from, a.id;

-- name: AbsenceOnDay :one
-- The employee's absence covering @day; a scheduled assignment may not lie inside one.
SELECT id, starts_on, ends_on FROM absences
WHERE employee_id = @employee_id AND starts_on <= @day AND ends_on >= @day
LIMIT 1;

-- name: WeekAbsences :many
-- The absences of the organisation's employees that meet [@first, @last]: dates and kind, no
-- amount. The kind is shown only to a reader with org.absences.view.
SELECT a.employee_id, a.starts_on, a.ends_on, a.kind
FROM absences a
JOIN employees e ON e.id = a.employee_id
WHERE e.org_id = @org_id AND a.starts_on <= @last AND a.ends_on >= @first
ORDER BY a.employee_id, a.starts_on;

-- name: WeekEvents :many
-- The events of the organisation that meet [@since, @until), one row per participant: name and time
-- only.
SELECT p.employee_id, ev.name, ev.starts_at, ev.ends_at
FROM events ev
JOIN event_participants p ON p.event_id = ev.id
WHERE ev.org_id = @org_id AND ev.starts_at < @until AND ev.ends_at > @since
ORDER BY ev.starts_at, ev.id, p.employee_id;
