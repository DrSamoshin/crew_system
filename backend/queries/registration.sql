-- name: InsertRegistrationInvitation :one
INSERT INTO registration_invitations (id, code, expires_at, created_by, created_at)
VALUES (gen_random_uuid(), $1, $2, $3, $4)
RETURNING id, code, expires_at, used_at, revoked_at, org_id, created_by, created_at;

-- name: ListRegistrationInvitations :many
-- Every registration invitation, newest first, with the organisation a used one created.
SELECT ri.id, ri.code, ri.expires_at, ri.used_at, ri.revoked_at, ri.org_id, ri.created_by,
       ri.created_at, o.name AS org_name
FROM registration_invitations ri
LEFT JOIN organisations o ON o.id = ri.org_id
ORDER BY ri.created_at DESC, ri.id;

-- name: RegistrationInvitationForUpdate :one
SELECT id, code, expires_at, used_at, revoked_at, org_id, created_by, created_at
FROM registration_invitations WHERE id = $1 FOR UPDATE;

-- name: RevokeRegistrationInvitation :exec
UPDATE registration_invitations SET revoked_at = $2 WHERE id = $1;

-- name: RegistrationInvitationByCode :one
SELECT id, code, expires_at, used_at, revoked_at, org_id, created_by, created_at
FROM registration_invitations WHERE code = $1;

-- name: RegistrationInvitationByCodeForUpdate :one
SELECT id, code, expires_at, used_at, revoked_at, org_id, created_by, created_at
FROM registration_invitations WHERE code = $1 FOR UPDATE;

-- name: UseRegistrationInvitation :exec
UPDATE registration_invitations SET used_at = $2, org_id = $3 WHERE id = $1;

-- name: InsertOrganisation :one
INSERT INTO organisations (id, name, created_at, updated_at)
VALUES (gen_random_uuid(), $1, @now, @now)
RETURNING id;

-- name: InsertOwnerRole :one
INSERT INTO roles (id, level, org_id, name, is_owner, created_at, updated_at)
VALUES (gen_random_uuid(), 'org', $1, 'Owner', true, @now, @now)
RETURNING id;

-- name: InsertRoleRight :one
INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)
RETURNING id;

-- name: UserDisplayName :one
SELECT display_name FROM users WHERE id = $1;

-- name: UserNameAndEmail :one
-- Who is signed in, for GET /v1/me: the email is only shown, never used to find a user.
SELECT display_name, email FROM users WHERE id = $1;

-- name: InsertFounder :one
-- The founder: an employee linked to the user, created by nobody.
INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
VALUES (gen_random_uuid(), $1, $2, $3, @now, @now)
RETURNING id;

-- name: InsertFounderRole :one
-- The founder's Owner role from the day, with no pay and created by nobody.
INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
VALUES (gen_random_uuid(), $1, $2, @starts_on, @now, @now)
RETURNING id;

-- name: InsertFirstVacationNorm :one
-- The norm written with the organisation, created by nobody.
INSERT INTO vacation_norms (id, org_id, days_per_year, starts_on, created_at, updated_at)
VALUES (gen_random_uuid(), $1, $2, @starts_on, @now, @now)
RETURNING id;
