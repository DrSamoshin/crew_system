-- name: PayrollRows :many
-- The employees' roles in the organisation overlapping [@first, @last], with pay as text (empty for
-- none).
SELECT er.employee_id, er.id, er.role_id, er.starts_on, er.ends_on,
       COALESCE(er.salary::text, '')::text AS salary,
       COALESCE(er.hourly_rate::text, '')::text AS hourly_rate,
       COALESCE(er.shift_rate::text, '')::text AS shift_rate
FROM employee_roles er
JOIN employees e ON e.id = er.employee_id
WHERE e.org_id = @org_id AND er.employee_id = ANY(@employee_ids::uuid[])
  AND er.starts_on <= @last AND (er.ends_on IS NULL OR er.ends_on >= @first)
ORDER BY er.starts_on, er.id;

-- name: PayrollRowPoints :many
SELECT employee_role_id, point_id FROM employee_role_points
WHERE employee_role_id = ANY(@row_ids::uuid[]) ORDER BY point_id;

-- name: PayrollShifts :many
-- The employees' assignments on shifts of the organisation's points dated in [@first, @last], with
-- their seconds worked: actual or planned times, zero when missed; and whether they were missed.
SELECT a.employee_id, s.date, s.point_id, a.role_id, (a.status = 'missed')::boolean AS missed,
       CASE WHEN a.status = 'missed' THEN 0
            ELSE EXTRACT(EPOCH FROM (COALESCE(a.actual_to, a.planned_to) - COALESCE(a.actual_from, a.planned_from)))
       END::bigint AS seconds
FROM shift_assignments a
JOIN shifts s ON s.id = a.shift_id
JOIN points p ON p.id = s.point_id
WHERE p.org_id = @org_id AND a.employee_id = ANY(@employee_ids::uuid[]) AND s.date BETWEEN @first AND @last
ORDER BY s.date, a.planned_from;

-- name: PayrollAbsences :many
-- The employees' absences touching [@first, @last], amounts as text (empty while there is none).
SELECT a.employee_id, a.id, a.kind, a.starts_on, a.ends_on, COALESCE(a.amount::text, '')::text AS amount,
       COALESCE(a.calculated_amount::text, '')::text AS calculated_amount
FROM absences a
JOIN employees e ON e.id = a.employee_id
WHERE e.org_id = @org_id AND a.employee_id = ANY(@employee_ids::uuid[]) AND a.starts_on <= @last AND a.ends_on >= @first
ORDER BY a.starts_on;

-- name: PayrollFirstRoleDays :many
-- The first day each of the employees held a role; none for an employee never given one.
SELECT employee_id, MIN(starts_on)::date AS starts_on FROM employee_roles
WHERE employee_id = ANY(@employee_ids::uuid[]) GROUP BY employee_id;

-- name: PayrollEmployees :many
-- The organisation's employees holding a role on some day of [@first, @last], by name.
SELECT e.id, e.display_name
FROM employees e
WHERE e.org_id = @org_id
  AND EXISTS (SELECT 1 FROM employee_roles er
              WHERE er.employee_id = e.id AND er.starts_on <= @last
                AND (er.ends_on IS NULL OR er.ends_on >= @first))
ORDER BY LOWER(e.display_name), e.id;

-- name: PayrollEmployee :one
SELECT id, display_name FROM employees WHERE org_id = @org_id AND id = @id;

-- name: PayrollPoints :many
-- Every point of the organisation with its working period, first created first.
SELECT id, name, opens_on, closes_on FROM points WHERE org_id = $1 ORDER BY created_at, id;

-- name: PayrollRoleNames :many
SELECT id, name FROM roles WHERE org_id = $1;

-- name: PointsSecondsWorked :many
-- The seconds worked in the shifts of each point of the organisation dated in [@first, @last]: actual or
-- planned times, nothing for a missed assignment (#770). A point without such shifts has no row.
SELECT s.point_id, COALESCE(sum(EXTRACT(EPOCH FROM (COALESCE(a.actual_to, a.planned_to) - COALESCE(a.actual_from, a.planned_from)))), 0)::bigint AS seconds
FROM shift_assignments a
JOIN shifts s ON s.id = a.shift_id
JOIN points p ON p.id = s.point_id
WHERE p.org_id = @org_id AND a.status <> 'missed' AND s.date BETWEEN @first AND @last
GROUP BY s.point_id;
