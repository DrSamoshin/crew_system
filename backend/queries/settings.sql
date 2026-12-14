-- name: OrganisationName :one
SELECT name FROM organisations WHERE id = $1;

-- name: LockOrganisation :one
-- The organisation's name, locked until the transaction ends, so changes to its settings run one
-- at a time.
SELECT name FROM organisations WHERE id = $1 FOR UPDATE;

-- name: RenameOrganisation :exec
UPDATE organisations SET name = @name, updated_at = @now WHERE id = @id;

-- name: VacationNorms :many
-- Every norm of the organisation, the latest first.
SELECT id, days_per_year, starts_on FROM vacation_norms WHERE org_id = $1 ORDER BY starts_on DESC;

-- name: VacationNormFrom :one
-- The norm from that day, if any, locked until the transaction ends.
SELECT id, days_per_year FROM vacation_norms WHERE org_id = $1 AND starts_on = $2 FOR UPDATE;

-- name: ReplaceVacationNorm :exec
UPDATE vacation_norms SET days_per_year = @days_per_year, updated_at = @now
WHERE id = @id;

-- name: InsertVacationNorm :one
INSERT INTO vacation_norms (id, org_id, days_per_year, starts_on, created_by, created_at, updated_at)
VALUES (gen_random_uuid(), @org_id, @days_per_year, @starts_on, @created_by, @now, @now)
RETURNING id;
