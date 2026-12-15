-- name: EmployeeInOrg :one
SELECT EXISTS (SELECT 1 FROM employees WHERE org_id = @org_id AND id = @id);

-- name: EmployeeRolePeriods :many
-- The periods of every role the employee was ever given; ends_on is inclusive, null while it runs.
SELECT starts_on, ends_on FROM employee_roles WHERE employee_id = $1 ORDER BY starts_on;

-- name: PaidVacationDaysBefore :one
-- The days of the employee's paid vacations that started before the day, all of each one's days.
SELECT COALESCE(SUM(ends_on - starts_on + 1), 0)::bigint
FROM absences
WHERE employee_id = @employee_id AND kind = 'paid_vacation' AND starts_on < @day;

-- name: InsertAbsence :one
INSERT INTO absences (id, employee_id, kind, starts_on, ends_on, calculated_amount, amount, created_by,
                      created_at, updated_at)
VALUES (gen_random_uuid(), @employee_id, @kind, @starts_on, @ends_on, sqlc.narg(calculated_amount)::numeric,
        sqlc.narg(amount)::numeric, @created_by, @now, @now)
RETURNING id;

-- name: AbsenceForUpdate :one
-- An absence of the employee in the organisation, amounts as text (empty while there is none).
SELECT a.id, a.kind, a.starts_on, a.ends_on,
       COALESCE(a.calculated_amount::text, '')::text AS calculated_amount,
       COALESCE(a.amount::text, '')::text AS amount
FROM absences a
JOIN employees e ON e.id = a.employee_id
WHERE a.id = @id AND a.employee_id = @employee_id AND e.org_id = @org_id
FOR UPDATE OF a;

-- name: UpdateAbsence :exec
UPDATE absences SET kind = @kind, starts_on = @starts_on, ends_on = @ends_on,
       calculated_amount = sqlc.narg(calculated_amount)::numeric, amount = sqlc.narg(amount)::numeric,
       updated_at = @now
WHERE id = @id;

-- name: DeleteAbsence :exec
DELETE FROM absences WHERE id = $1;

-- name: AbsencesEndingAfter :many
-- The employee's absences that end after @day, which ending a role on @day may leave uncovered.
SELECT id, kind, starts_on, ends_on FROM absences
WHERE employee_id = @employee_id AND ends_on > @day
ORDER BY starts_on;
