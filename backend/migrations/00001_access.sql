-- The tables a person, a session and the audit log need (#73). organisations is created here
-- because audit_records references it. See docs/operations/access/users.md, sessions.md, audit.md
-- and docs/operations/organisation/organisations.md.

-- +goose Up
CREATE TABLE organisations (
    id          UUID PRIMARY KEY,
    name        VARCHAR(100) NOT NULL,
    description TEXT,
    is_active   BOOLEAN NOT NULL DEFAULT true,
    created_at  TIMESTAMPTZ NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL
);

CREATE TABLE users (
    id           UUID PRIMARY KEY,
    display_name VARCHAR(100) NOT NULL,
    -- From the provider. Not unique and not an identity key.
    email        VARCHAR(255),
    is_active    BOOLEAN NOT NULL DEFAULT true,
    created_at   TIMESTAMPTZ NOT NULL,
    updated_at   TIMESTAMPTZ NOT NULL
);

CREATE TABLE oauth_accounts (
    id         UUID PRIMARY KEY,
    user_id    UUID NOT NULL REFERENCES users (id),
    provider   VARCHAR(20) NOT NULL,
    subject    VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    -- The only identity key there is.
    UNIQUE (provider, subject)
);

-- No token is stored, only the hash of the refresh token.
CREATE TABLE sessions (
    id           UUID PRIMARY KEY,
    user_id      UUID NOT NULL REFERENCES users (id),
    refresh_hash VARCHAR(64) NOT NULL,
    expires_at   TIMESTAMPTZ NOT NULL,
    revoked_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL
);

-- Append-only: no updated_at, and the trigger below refuses every change. Only two references,
-- never cascaded: organisations and users are never deleted.
CREATE TABLE audit_records (
    id          UUID PRIMARY KEY,
    occurred_at TIMESTAMPTZ NOT NULL,
    org_id      UUID REFERENCES organisations (id),
    user_id     UUID REFERENCES users (id),
    action      VARCHAR(100) NOT NULL,
    target_type VARCHAR(50),
    target_id   UUID,
    payload     JSONB NOT NULL
);

-- +goose StatementBegin
CREATE FUNCTION audit_records_append_only() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'audit_records is append-only: % is refused', TG_OP;
END;
$$;
-- +goose StatementEnd

-- Statement level, so it refuses even a statement that matches no row, whoever sends it.
CREATE TRIGGER audit_records_append_only
    BEFORE UPDATE OR DELETE OR TRUNCATE ON audit_records
    FOR EACH STATEMENT EXECUTE FUNCTION audit_records_append_only();

-- +goose Down
DROP TABLE audit_records;
DROP FUNCTION audit_records_append_only();
DROP TABLE sessions;
DROP TABLE oauth_accounts;
DROP TABLE users;
DROP TABLE organisations;
