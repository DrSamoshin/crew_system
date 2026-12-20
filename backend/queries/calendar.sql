-- name: CalendarEmployee :one
-- The employee of the organisation, by name.
SELECT id, display_name FROM employees WHERE org_id = @org_id AND id = @id;

-- name: CalendarSalaryDays :many
-- The schedule days of the employee's salaried rows that meet [@first, @last], with the row's
-- period and its role; times as HH:MM.
SELECT er.role_id, r.name AS role_name, er.starts_on, er.ends_on, ers.weekday,
       to_char(ers.starts_at, 'HH24:MI')::text AS starts_at, to_char(ers.ends_at, 'HH24:MI')::text AS ends_at
FROM employee_roles er
JOIN roles r ON r.id = er.role_id
JOIN employee_role_schedules ers ON ers.employee_role_id = er.id
WHERE er.employee_id = @employee_id AND er.salary IS NOT NULL
  AND er.starts_on <= @last AND (er.ends_on IS NULL OR er.ends_on >= @first)
ORDER BY r.name, er.role_id, er.starts_on, ers.weekday;

-- name: CalendarShifts :many
-- The employee's assignments at any point of the organisation on shifts dated in [@first, @last],
-- with the point, the role and the pay of the employee's row of that role in force on the shift's
-- date — the hourly rate, the rate per shift and the salary — each as text (empty for none).
SELECT a.id, s.date, p.id AS point_id, p.name AS point_name, p.timezone, a.role_id, r.name AS role_name,
       a.planned_from, a.planned_to, a.actual_from, a.actual_to, a.status, a.late, a.left_early,
       COALESCE(er.hourly_rate::text, '')::text AS hourly_rate,
       COALESCE(er.shift_rate::text, '')::text AS shift_rate,
       COALESCE(er.salary::text, '')::text AS salary
FROM shift_assignments a
JOIN shifts s ON s.id = a.shift_id
JOIN points p ON p.id = s.point_id
JOIN roles r ON r.id = a.role_id
LEFT JOIN LATERAL (SELECT er.hourly_rate, er.shift_rate, er.salary FROM employee_roles er
                   WHERE er.employee_id = a.employee_id AND er.role_id = a.role_id
                     AND er.starts_on <= s.date AND (er.ends_on IS NULL OR er.ends_on >= s.date)
                   LIMIT 1) er ON true
WHERE a.employee_id = @employee_id AND p.org_id = @org_id AND s.date BETWEEN @first AND @last
ORDER BY s.date, a.planned_from, a.id;

-- name: CalendarAbsences :many
-- The employee's absences that meet [@first, @last], amounts as text (empty while there is none).
SELECT id, kind, starts_on, ends_on,
       COALESCE(calculated_amount::text, '')::text AS calculated_amount,
       COALESCE(amount::text, '')::text AS amount
FROM absences
WHERE employee_id = @employee_id AND starts_on <= @last AND ends_on >= @first
ORDER BY starts_on;

-- name: CalendarEvents :many
-- The organisation's events the employee takes part in that meet [@window_from, @window_to).
SELECT e.id, e.name, e.starts_at, e.ends_at, COALESCE(e.address, '')::text AS address
FROM events e
JOIN event_participants ep ON ep.event_id = e.id
WHERE ep.employee_id = @employee_id AND e.org_id = @org_id AND e.starts_at < @window_to AND e.ends_at > @window_from
ORDER BY e.starts_at, e.id;

-- name: CalendarEventParticipants :many
-- The participants of the events, for those who may change them.
SELECT event_id, employee_id FROM event_participants
WHERE event_id = ANY(@event_ids::uuid[])
ORDER BY event_id, employee_id;
