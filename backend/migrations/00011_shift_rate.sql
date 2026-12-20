-- A rate per shift on roles and employees' roles, and one form of pay at most among a salary, an
-- hourly rate and a rate per shift (#506, story #504). Expand only, one additive step: the new
-- columns are null on every existing row, so every row that passed the old checks passes the new
-- ones and no row is converted. employee_role_schedules stays; a later migration drops it after the
-- shifts_every_pay release. Nothing writes a rate per shift while that flag is off, so Down is
-- safe until then. See docs/operations/access/memberships.md#roles and #employee_roles.

-- +goose Up
ALTER TABLE roles ADD COLUMN default_shift_rate NUMERIC(10, 2);
ALTER TABLE employee_roles ADD COLUMN shift_rate NUMERIC(10, 2)
    CONSTRAINT employee_roles_shift_rate_check CHECK (shift_rate >= 0);

ALTER TABLE roles DROP CONSTRAINT roles_paid_one_way;
ALTER TABLE roles ADD CONSTRAINT roles_paid_one_way
    CHECK (num_nonnulls(default_salary, default_hourly_rate, default_shift_rate) <= 1);
ALTER TABLE employee_roles DROP CONSTRAINT employee_roles_paid_one_way;
ALTER TABLE employee_roles ADD CONSTRAINT employee_roles_paid_one_way
    CHECK (num_nonnulls(salary, hourly_rate, shift_rate) <= 1);

-- Pay only on org and point roles. roles_check1 is the name PostgreSQL gave the unnamed check of
-- 00002_roles.sql.
ALTER TABLE roles DROP CONSTRAINT roles_check1;
ALTER TABLE roles ADD CONSTRAINT roles_pay_only_org_point
    CHECK (level IN ('org', 'point')
        OR (default_salary IS NULL AND default_hourly_rate IS NULL AND default_shift_rate IS NULL));

-- +goose Down
ALTER TABLE roles DROP CONSTRAINT roles_pay_only_org_point;
ALTER TABLE roles ADD CONSTRAINT roles_check1
    CHECK (level IN ('org', 'point') OR (default_salary IS NULL AND default_hourly_rate IS NULL));

ALTER TABLE employee_roles DROP CONSTRAINT employee_roles_paid_one_way;
ALTER TABLE employee_roles ADD CONSTRAINT employee_roles_paid_one_way
    CHECK (salary IS NULL OR hourly_rate IS NULL);
ALTER TABLE roles DROP CONSTRAINT roles_paid_one_way;
ALTER TABLE roles ADD CONSTRAINT roles_paid_one_way
    CHECK (default_salary IS NULL OR default_hourly_rate IS NULL);

ALTER TABLE employee_roles DROP COLUMN shift_rate;
ALTER TABLE roles DROP COLUMN default_shift_rate;
