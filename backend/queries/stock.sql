-- What whoever works with a point's stock reads without catalog.view or points.view (#778).
-- See docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.

-- name: StockPoints :many
-- The organisation's points with their timezone, closing date and whether they work with "to stock",
-- by name in any letter case.
SELECT id, name, timezone, closes_on, orders_to_stock
FROM points
WHERE org_id = @org_id
ORDER BY LOWER(name), id;

-- name: StockCards :many
-- The organisation's shown ingredients: what can be in stock, with its category and unit, by name in
-- any letter case.
SELECT p.id, p.name, c.name AS category_name, p.base_unit
FROM products p
JOIN product_categories c ON c.id = p.category_id
WHERE p.org_id = @org_id AND p.is_stored AND p.is_active
ORDER BY LOWER(p.name), p.id;

-- name: InsertStockMovement :one
-- A movement, append-only (#777): every change to a balance writes one. See
-- docs/operations/stock/stock-movements.md.
INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, user_id, inventory_id,
                             cancels_id, occurred_on, created_at)
VALUES (gen_random_uuid(), @point_id, @product_id, @type, @quantity::numeric, @amount::numeric,
        sqlc.narg(user_id)::uuid, sqlc.narg(inventory_id)::uuid, sqlc.narg(cancels_id)::uuid, @occurred_on,
        @now)
RETURNING id;
