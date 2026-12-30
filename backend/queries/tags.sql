-- The organisation's list of tags for orders (#1112, story #1099). See docs/operations/selling/tags.md.

-- name: Tags :many
-- The organisation's tags, each with whether an order carries it: shown ones first, hidden ones last,
-- each group by name in any letter case.
SELECT t.id, t.name, t.is_active,
       EXISTS (SELECT 1 FROM order_tags ot WHERE ot.tag_id = t.id)::boolean AS used
FROM tags t
WHERE t.org_id = $1
ORDER BY t.is_active DESC, LOWER(t.name), t.id;

-- name: LockOrganisationTags :one
-- The organisation, locked until the transaction ends, so two tags cannot take one name at once.
SELECT id FROM organisations WHERE id = $1 FOR UPDATE;

-- name: TagNameTaken :one
-- Whether another tag of the organisation has the name, in any letter case.
SELECT EXISTS (
    SELECT 1 FROM tags
    WHERE org_id = @org_id AND LOWER(name) = LOWER(@name)
      AND (sqlc.narg(except_id)::uuid IS NULL OR id <> sqlc.narg(except_id)::uuid)
);

-- name: InsertTag :one
INSERT INTO tags (id, org_id, name, is_active, created_at, updated_at)
VALUES (gen_random_uuid(), @org_id, @name, true, @now, @now)
RETURNING id;

-- name: LockTag :one
-- The tag of the organisation, locked until the transaction ends, with whether an order carries it.
SELECT t.id, t.name, t.is_active,
       EXISTS (SELECT 1 FROM order_tags ot WHERE ot.tag_id = t.id)::boolean AS used
FROM tags t
WHERE t.org_id = @org_id AND t.id = @id
FOR UPDATE OF t;

-- name: UpdateTag :exec
UPDATE tags SET name = @name, is_active = @is_active, updated_at = @now WHERE id = @id;

-- name: DeleteTag :exec
DELETE FROM tags WHERE id = $1;
