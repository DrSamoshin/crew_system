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
