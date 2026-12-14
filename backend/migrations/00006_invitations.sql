-- The invitation that links a user to an employee (#120). See
-- docs/operations/access/memberships.md#invitations.

-- +goose Up
-- Written for an employee; grants no role of its own. Single use, revocable; the row stays.
CREATE TABLE invitations (
    id          UUID PRIMARY KEY,
    employee_id UUID NOT NULL REFERENCES employees (id),
    -- Also what the link carries.
    code        VARCHAR(32) NOT NULL UNIQUE,
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ,
    -- Set when it is revoked before use.
    revoked_at  TIMESTAMPTZ,
    created_by  UUID NOT NULL REFERENCES users (id),
    created_at  TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE invitations;
