-- A role is paid one way: a salary or an hourly rate, never both, for a role's default pay and for
-- an employee's role alike (#325, story #322). A single additive step: the database is empty, so
-- the checks are added as they are and no row is converted. The API refuses both first (#324).
-- See docs/operations/access/memberships.md#roles, #employee_roles and
-- docs/operations/_todo.md#resolved.

-- +goose Up
ALTER TABLE roles ADD CONSTRAINT roles_paid_one_way
    CHECK (default_salary IS NULL OR default_hourly_rate IS NULL);
ALTER TABLE employee_roles ADD CONSTRAINT employee_roles_paid_one_way
    CHECK (salary IS NULL OR hourly_rate IS NULL);

-- +goose Down
ALTER TABLE employee_roles DROP CONSTRAINT employee_roles_paid_one_way;
ALTER TABLE roles DROP CONSTRAINT roles_paid_one_way;
