-- name: PayTaxLists :many
-- Every list of taxes on pay of the organisation, the latest first.
SELECT id, starts_on FROM pay_tax_lists WHERE org_id = $1 ORDER BY starts_on DESC;

-- name: PayTaxRates :many
-- The taxes of every list of the organisation, each list's in the order they were entered.
SELECT r.list_id, r.name, r.kind, r.percent::text AS percent, r.position
FROM pay_tax_rates r
JOIN pay_tax_lists l ON l.id = r.list_id
WHERE l.org_id = $1
ORDER BY l.starts_on DESC, r.position;

-- name: PayTaxListFrom :one
-- The list from that month, if any, locked until the transaction ends.
SELECT id, created_by FROM pay_tax_lists WHERE org_id = $1 AND starts_on = $2 FOR UPDATE;

-- name: PayTaxRatesOfList :many
-- The taxes of one list, in the order they were entered.
SELECT id, name, kind, percent::text AS percent, position
FROM pay_tax_rates WHERE list_id = $1 ORDER BY position;

-- name: InsertPayTaxList :one
INSERT INTO pay_tax_lists (id, org_id, starts_on, created_by, created_at, updated_at)
VALUES (gen_random_uuid(), @org_id, @starts_on, @created_by, @now, @now)
RETURNING id;

-- name: TouchPayTaxList :exec
-- A list replaced for its month keeps its row; its taxes are written anew.
UPDATE pay_tax_lists SET updated_at = @now WHERE id = @id;

-- name: InsertPayTaxRate :one
INSERT INTO pay_tax_rates (id, list_id, name, kind, percent, position)
VALUES (gen_random_uuid(), @list_id, @name, @kind, @percent::numeric, @position)
RETURNING id;

-- name: DeletePayTaxRates :exec
-- The taxes of a list, before they are replaced or the list is deleted.
DELETE FROM pay_tax_rates WHERE list_id = $1;

-- name: DeletePayTaxList :exec
DELETE FROM pay_tax_lists WHERE id = $1;

-- name: PayTaxRatesInForce :many
-- The taxes of the list in force on the day: the one with the latest month not after it, in the
-- order they were entered. None when no list is in force.
SELECT name, kind, percent::text AS percent
FROM pay_tax_rates
WHERE list_id = (
    SELECT id FROM pay_tax_lists
    WHERE org_id = @org_id AND starts_on <= @day
    ORDER BY starts_on DESC
    LIMIT 1
)
ORDER BY position;
