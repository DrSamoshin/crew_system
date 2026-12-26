-- Claude's connections: the connection of an application to a user, the organisations it reads and
-- its one-time authorisation codes (#691, story #689), and the two claude rights given to the roles
-- that hold every right: the platform's Administrator and every organisation's Owner. Expand only:
-- nothing existing changes, so the running version is unaffected. Nothing writes a connection
-- before the claude release turns its flag on, so Down loses nothing until then. See
-- docs/operations/access/claude.md#tables and
-- docs/operations/access/rights-and-roles.md#features-of-the-first-release.

-- +goose Up
CREATE TABLE connections (
    id                    UUID PRIMARY KEY,
    user_id               UUID NOT NULL REFERENCES users (id),
    -- The address of the application's document.
    client_id             VARCHAR(255) NOT NULL,
    -- "Claude", "Claude Code": as the document names it.
    client_name           VARCHAR(100) NOT NULL,
    -- Null until the code is exchanged.
    refresh_hash          VARCHAR(64),
    -- The token before it; presented again, it revokes the connection.
    previous_refresh_hash VARCHAR(64),
    -- The code's own expiry until it is exchanged, then 30 days on with every refresh.
    expires_at            TIMESTAMPTZ NOT NULL,
    last_used_at          TIMESTAMPTZ,
    revoked_at            TIMESTAMPTZ,
    created_at            TIMESTAMPTZ NOT NULL
);

CREATE INDEX connections_user_id_idx ON connections (user_id);

-- The organisations shown on the consent page.
CREATE TABLE connection_organisations (
    connection_id UUID NOT NULL REFERENCES connections (id),
    org_id        UUID NOT NULL REFERENCES organisations (id),
    created_at    TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (connection_id, org_id)
);

CREATE TABLE authorisation_codes (
    code_hash      VARCHAR(64) PRIMARY KEY,
    connection_id  UUID NOT NULL REFERENCES connections (id),
    redirect_uri   VARCHAR(500) NOT NULL,
    code_challenge VARCHAR(128) NOT NULL,
    -- A minute.
    expires_at     TIMESTAMPTZ NOT NULL,
    used_at        TIMESTAMPTZ
);

-- claude has view only. A role that already holds a right keeps its row: an organisation registered
-- after the claude rights join the catalogue (#692) has an Owner holding them.
INSERT INTO role_rights (id, role_id, "right")
SELECT gen_random_uuid(), r.id, c."right"
FROM roles r
CROSS JOIN (VALUES ('org.claude.view'), ('point.claude.view')) AS c ("right")
WHERE ((r.level = 'platform' AND r.name = 'Administrator') OR r.is_owner)
  AND NOT EXISTS (
      SELECT 1 FROM role_rights rr WHERE rr.role_id = r.id AND rr."right" = c."right"
  );

-- +goose Down
-- The claude rights are removed from every role, not only from Administrator and Owner: without
-- the tables the feature does not exist, so no role may keep a right to it.
DELETE FROM role_rights WHERE "right" IN ('org.claude.view', 'point.claude.view');

DROP TABLE authorisation_codes;
DROP TABLE connection_organisations;
DROP TABLE connections;
