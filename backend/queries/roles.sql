-- name: OrgRoles :many
-- The organisation's roles, Owner first, each with the number of
-- employees holding it on the day. Pay is text, empty when there is none.
SELECT r.id, r.level, r.name, r.is_owner, (r.archived_at IS NOT NULL)::boolean AS archived,
       COALESCE(r.default_salary::text, '')::text AS default_salary,
       COALESCE(r.default_hourly_rate::text, '')::text AS default_hourly_rate,
       COALESCE(r.default_shift_rate::text, '')::text AS default_shift_rate,
       (SELECT count(DISTINCT er.employee_id) FROM employee_roles er
        WHERE er.role_id = r.id AND er.starts_on <= @day
          AND (er.ends_on IS NULL OR er.ends_on >= @day))::bigint AS employees
FROM roles r
WHERE r.org_id = @org_id
  AND (sqlc.narg(role_id)::uuid IS NULL OR r.id = sqlc.narg(role_id)::uuid)
ORDER BY r.is_owner DESC, LOWER(r.name), r.id;

-- name: RightsOfRoles :many
SELECT role_id, "right" FROM role_rights WHERE role_id = ANY(@role_ids::uuid[]) ORDER BY "right" COLLATE "C";

-- name: OrgRoleForUpdate :one
-- A role of the organisation, locked until the transaction ends. Pay is
-- text, empty when there is none.
SELECT id, level, name, is_owner, (archived_at IS NOT NULL)::boolean AS archived,
       COALESCE(default_salary::text, '')::text AS default_salary,
       COALESCE(default_hourly_rate::text, '')::text AS default_hourly_rate,
       COALESCE(default_shift_rate::text, '')::text AS default_shift_rate
FROM roles
WHERE id = @id AND org_id = @org_id
FOR UPDATE;

-- name: RoleNameTaken :one
-- Whether another role of the organisation at the level has the name, in any letter case.
SELECT EXISTS (
    SELECT 1 FROM roles
    WHERE org_id = @org_id AND level = @level AND LOWER(name) = LOWER(@name)
      AND (sqlc.narg(except_id)::uuid IS NULL OR id <> sqlc.narg(except_id)::uuid)
);

-- name: InsertRole :one
INSERT INTO roles (id, level, org_id, name, default_salary, default_hourly_rate, default_shift_rate,
                   created_at, updated_at)
VALUES (gen_random_uuid(), @level, @org_id, @name,
        (sqlc.narg(default_salary)::text)::numeric, (sqlc.narg(default_hourly_rate)::text)::numeric,
        (sqlc.narg(default_shift_rate)::text)::numeric, @now, @now)
RETURNING id;

-- name: UpdateRole :exec
UPDATE roles
SET name = @name,
    default_salary = (sqlc.narg(default_salary)::text)::numeric,
    default_hourly_rate = (sqlc.narg(default_hourly_rate)::text)::numeric,
    default_shift_rate = (sqlc.narg(default_shift_rate)::text)::numeric,
    updated_at = @now
WHERE id = @id;

-- name: RoleRightRows :many
SELECT id, "right" FROM role_rights WHERE role_id = $1;

-- name: DeleteRoleRight :exec
DELETE FROM role_rights WHERE id = $1;

-- name: LockOrganisationRoles :one
-- The organisation, locked until the transaction ends, so changes to its roles run one at a time.
SELECT id FROM organisations WHERE id = $1 FOR UPDATE;

-- name: RoleEverHeld :one
-- Whether any employee has ever held the role, past, current or future assignments alike.
SELECT EXISTS (SELECT 1 FROM employee_roles WHERE role_id = $1);

-- name: ArchiveRole :exec
UPDATE roles SET archived_at = @now, updated_at = @now WHERE id = @id;

-- name: DeleteRole :exec
-- Its role_rights rows go with it.
DELETE FROM roles WHERE id = $1;
