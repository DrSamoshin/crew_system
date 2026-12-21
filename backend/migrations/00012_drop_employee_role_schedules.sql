-- The contract step of story #504 (#520): the weekly schedule of a salary is gone since the
-- shifts_every_pay release — a salary's days are its shifts — and nothing reads or writes
-- employee_role_schedules any more. Its rows, the weekdays and hours of salaries given before the
-- release, are discarded, not copied. Down recreates the table empty, as 00003_org_people.sql
-- created it; the dropped rows are not restored. See docs/operations/access/memberships.md#employee_roles.

-- +goose Up
DROP TABLE employee_role_schedules;

-- +goose Down
CREATE TABLE employee_role_schedules (
    id               UUID PRIMARY KEY,
    employee_role_id UUID NOT NULL REFERENCES employee_roles (id),
    -- 1 Monday to 7 Sunday.
    weekday          SMALLINT NOT NULL CHECK (weekday BETWEEN 1 AND 7),
    starts_at        TIME NOT NULL,
    -- Earlier than starts_at means past midnight.
    ends_at          TIME NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL,
    UNIQUE (employee_role_id, weekday)
);
