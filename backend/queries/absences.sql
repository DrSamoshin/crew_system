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
