-- The organisation's list of discounts (#1111, story #1099). See docs/operations/discounts/directory.md and
-- discounts.md.

-- name: Discounts :many
-- The organisation's discounts, each with whether an order line took it: shown ones first, hidden ones
-- last, each group by name in any letter case.
SELECT d.id, d.name, d.kind, d.value::text AS value, d.is_active,
       EXISTS (SELECT 1 FROM order_lines l WHERE l.discount_id = d.id)::boolean AS used
FROM discounts d
WHERE d.org_id = $1
ORDER BY d.is_active DESC, LOWER(d.name), d.id;

-- name: LockOrganisationDiscounts :one
-- The organisation, locked until the transaction ends, so two discounts cannot take one name at once.
SELECT id FROM organisations WHERE id = $1 FOR UPDATE;

-- name: DiscountNameTaken :one
-- Whether another discount of the organisation has the name, in any letter case.
SELECT EXISTS (
    SELECT 1 FROM discounts
    WHERE org_id = @org_id AND LOWER(name) = LOWER(@name)
      AND (sqlc.narg(except_id)::uuid IS NULL OR id <> sqlc.narg(except_id)::uuid)
);

-- name: InsertDiscount :one
INSERT INTO discounts (id, org_id, name, kind, value, is_active, created_at, updated_at)
VALUES (gen_random_uuid(), @org_id, @name, @kind, @value::numeric, true, @now, @now)
RETURNING id;

-- name: LockDiscount :one
-- The discount of the organisation, locked until the transaction ends, with whether an order line took it.
SELECT d.id, d.name, d.kind, d.value::text AS value, d.is_active,
       EXISTS (SELECT 1 FROM order_lines l WHERE l.discount_id = d.id)::boolean AS used
FROM discounts d
WHERE d.org_id = @org_id AND d.id = @id
FOR UPDATE OF d;

-- name: UpdateDiscount :exec
UPDATE discounts
SET name = @name, kind = @kind, value = @value::numeric, is_active = @is_active, updated_at = @now
WHERE id = @id;

-- name: DeleteDiscount :exec
DELETE FROM discounts WHERE id = $1;
