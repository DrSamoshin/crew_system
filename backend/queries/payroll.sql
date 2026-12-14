-- name: PayrollRows :many
-- The employee's roles in the organisation overlapping [@first, @last], with pay as text (empty for
-- none).
SELECT er.id, er.role_id, er.starts_on, er.ends_on,
       COALESCE(er.salary::text, '')::text AS salary,
       COALESCE(er.hourly_rate::text, '')::text AS hourly_rate
FROM employee_roles er
JOIN employees e ON e.id = er.employee_id
WHERE e.org_id = @org_id AND er.employee_id = @employee_id
  AND er.starts_on <= @last AND (er.ends_on IS NULL OR er.ends_on >= @first)
ORDER BY er.starts_on, er.id;

-- name: PayrollRowPoints :many
SELECT employee_role_id, point_id FROM employee_role_points
WHERE employee_role_id = ANY(@row_ids::uuid[]) ORDER BY point_id;

-- name: PayrollRowWeekdays :many
SELECT employee_role_id, weekday FROM employee_role_schedules
WHERE employee_role_id = ANY(@row_ids::uuid[]) ORDER BY weekday;

-- name: PayrollShifts :many
-- The employee's assignments on shifts of the organisation's points dated in [@first, @last], with
-- their seconds worked: actual or planned times, zero when missed.
SELECT s.date, s.point_id, a.role_id,
       CASE WHEN a.status = 'missed' THEN 0
            ELSE EXTRACT(EPOCH FROM (COALESCE(a.actual_to, a.planned_to) - COALESCE(a.actual_from, a.planned_from)))
       END::bigint AS seconds
FROM shift_assignments a
JOIN shifts s ON s.id = a.shift_id
JOIN points p ON p.id = s.point_id
WHERE p.org_id = @org_id AND a.employee_id = @employee_id AND s.date BETWEEN @first AND @last
ORDER BY s.date, a.planned_from;

-- name: PayrollAbsences :many
-- The employee's absences touching [@first, @last], amount as text (empty while waiting for one).
SELECT a.id, a.starts_on, a.ends_on, COALESCE(a.amount::text, '')::text AS amount
FROM absences a
JOIN employees e ON e.id = a.employee_id
WHERE e.org_id = @org_id AND a.employee_id = @employee_id AND a.starts_on <= @last AND a.ends_on >= @first
ORDER BY a.starts_on;
