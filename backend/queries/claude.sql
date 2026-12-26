-- name: ClaudeOrganisationsOfUser :many
-- The active organisations where the user holds claude on @day: a role valid that day, at the
-- organisation or at a point, holding org.claude.view or point.claude.view. With the employee the
-- user is there. See docs/operations/access/claude.md#who-may-connect.
SELECT DISTINCT o.id, o.name, e.id AS employee_id
FROM employees e
JOIN organisations o ON o.id = e.org_id
JOIN employee_roles er ON er.employee_id = e.id
  AND er.starts_on <= @day AND (er.ends_on IS NULL OR er.ends_on >= @day)
JOIN role_rights rr ON rr.role_id = er.role_id
WHERE e.user_id = @user_id AND o.is_active
  AND rr."right" IN ('org.claude.view', 'point.claude.view')
ORDER BY o.name, o.id;

-- name: LiveConnectionsOfClient :many
-- The user's connections of one application that have not ended: not revoked and not expired.
-- Connecting the application again revokes them. Locked, so two Allows run one after the other.
SELECT id FROM connections
WHERE user_id = @user_id AND client_id = @client_id AND revoked_at IS NULL AND expires_at > @now
ORDER BY created_at, id
FOR UPDATE;

-- name: RevokeConnection :exec
UPDATE connections SET revoked_at = @now WHERE id = @id;

-- name: OrganisationsOfConnection :many
SELECT org_id FROM connection_organisations WHERE connection_id = $1 ORDER BY org_id;

-- name: InsertConnection :one
INSERT INTO connections (id, user_id, client_id, client_name, expires_at, created_at)
VALUES (gen_random_uuid(), @user_id, @client_id, @client_name, @expires_at, @now)
RETURNING id;

-- name: InsertConnectionOrganisation :exec
INSERT INTO connection_organisations (connection_id, org_id, created_at)
VALUES (@connection_id, @org_id, @now);

-- name: InsertAuthorisationCode :exec
INSERT INTO authorisation_codes (code_hash, connection_id, redirect_uri, code_challenge, expires_at)
VALUES (@code_hash, @connection_id, @redirect_uri, @code_challenge, @expires_at);

-- name: CodeForExchange :one
-- A code with its connection, locked: a code is exchanged once.
SELECT ac.connection_id, ac.redirect_uri, ac.code_challenge, ac.expires_at, ac.used_at,
       c.user_id, c.client_id, c.expires_at AS connection_expires_at, c.revoked_at
FROM authorisation_codes ac
JOIN connections c ON c.id = ac.connection_id
WHERE ac.code_hash = @code_hash
FOR UPDATE OF ac, c;

-- name: UseCode :exec
UPDATE authorisation_codes SET used_at = @now WHERE code_hash = @code_hash;

-- name: StartConnection :exec
-- The code exchanged: the connection's first refresh token, and 30 days on.
UPDATE connections SET refresh_hash = @refresh_hash, expires_at = @expires_at WHERE id = @id;

-- name: ConnectionByRefresh :one
-- The connection whose current refresh token this is, locked: a token is rotated once.
SELECT id, user_id, client_id, expires_at, revoked_at FROM connections
WHERE refresh_hash = @refresh_hash
FOR UPDATE;

-- name: ConnectionByPreviousRefresh :one
-- The connection whose previous refresh token this is: presented again, it revokes the connection.
SELECT id, user_id, revoked_at FROM connections
WHERE previous_refresh_hash = @refresh_hash
FOR UPDATE;

-- name: RotateRefresh :exec
UPDATE connections
SET previous_refresh_hash = refresh_hash, refresh_hash = @refresh_hash, expires_at = @expires_at
WHERE id = @id;

-- name: ConnectionRevokedAt :one
-- Whether the connection is revoked, locked: it is revoked, and recorded, once.
SELECT revoked_at FROM connections WHERE id = $1 FOR UPDATE;

-- name: ConnectionForRequest :one
-- What a question to the MCP server checks of its connection.
SELECT user_id, refresh_hash, expires_at, revoked_at FROM connections WHERE id = $1;

-- name: TouchConnection :exec
UPDATE connections SET last_used_at = @now WHERE id = @id;

-- name: OpenOrganisationsOfConnection :many
-- The organisations open to a connection on @day: those it reads where the user holds claude on
-- @day, in an active organisation, with the employee the user is there.
-- See docs/operations/access/claude.md#who-may-connect.
SELECT DISTINCT o.id, o.name, e.id AS employee_id
FROM connection_organisations co
JOIN organisations o ON o.id = co.org_id
JOIN employees e ON e.org_id = o.id AND e.user_id = @user_id
JOIN employee_roles er ON er.employee_id = e.id
  AND er.starts_on <= @day AND (er.ends_on IS NULL OR er.ends_on >= @day)
JOIN role_rights rr ON rr.role_id = er.role_id
WHERE co.connection_id = @connection_id AND o.is_active
  AND rr."right" IN ('org.claude.view', 'point.claude.view')
ORDER BY o.name, o.id;

-- name: LiveConnectionsOfUser :many
-- The user's live connections: exchanged, neither revoked nor expired. See docs/web/claude.md#my-claude.
SELECT id, client_name, created_at, last_used_at FROM connections
WHERE user_id = @user_id AND refresh_hash IS NOT NULL AND revoked_at IS NULL AND expires_at > @now
ORDER BY created_at, id;

-- name: OrganisationNamesOfConnections :many
-- The organisations each of the user's connections reads: those it names, active, where the user
-- holds claude on @day. Any other is not there for Claude.
SELECT co.connection_id, o.id, o.name
FROM connection_organisations co
JOIN organisations o ON o.id = co.org_id
WHERE co.connection_id = ANY(@ids::uuid[]) AND o.is_active
  AND EXISTS (
      SELECT 1 FROM employees e
      JOIN employee_roles er ON er.employee_id = e.id
        AND er.starts_on <= @day AND (er.ends_on IS NULL OR er.ends_on >= @day)
      JOIN role_rights rr ON rr.role_id = er.role_id
      WHERE e.org_id = o.id AND e.user_id = @user_id
        AND rr."right" IN ('org.claude.view', 'point.claude.view'))
ORDER BY o.name, o.id;

-- name: LiveConnectionOfUser :one
-- One of the user's live connections, as My Claude lists them, locked: disconnected once.
SELECT id FROM connections
WHERE id = @id AND user_id = @user_id AND refresh_hash IS NOT NULL AND revoked_at IS NULL AND expires_at > @now
FOR UPDATE;

-- name: EmployeeClaude :one
-- Across the user's live connections that read the organisation: the earliest since, the latest
-- last used, and how many there are. See docs/web/claude.md#on-an-employees-card.
SELECT count(*)::int AS connections, min(c.created_at)::timestamptz AS since,
       max(c.last_used_at)::timestamptz AS last_used_at
FROM connections c
JOIN connection_organisations co ON co.connection_id = c.id AND co.org_id = @org_id
JOIN organisations o ON o.id = co.org_id AND o.is_active
WHERE c.user_id = @user_id AND c.refresh_hash IS NOT NULL AND c.revoked_at IS NULL AND c.expires_at > @now
  AND EXISTS (
      SELECT 1 FROM employees e
      JOIN employee_roles er ON er.employee_id = e.id
        AND er.starts_on <= @day AND (er.ends_on IS NULL OR er.ends_on >= @day)
      JOIN role_rights rr ON rr.role_id = er.role_id
      WHERE e.org_id = o.id AND e.user_id = @user_id
        AND rr."right" IN ('org.claude.view', 'point.claude.view'));

-- name: ConnectionsOfUserReadingOrg :many
-- The user's connections that have not ended and read the organisation, locked.
SELECT c.id FROM connections c
JOIN connection_organisations co ON co.connection_id = c.id AND co.org_id = @org_id
WHERE c.user_id = @user_id AND c.revoked_at IS NULL AND c.expires_at > @now
ORDER BY c.id
FOR UPDATE OF c;

-- name: RemoveConnectionOrganisation :exec
DELETE FROM connection_organisations WHERE connection_id = @connection_id AND org_id = @org_id;
