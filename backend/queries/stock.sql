-- What whoever works with a point's stock reads without catalog.view or points.view (#778).
-- See docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.

-- name: StockPoints :many
-- The organisation's points with their timezone and closing date, by name in any letter case.
SELECT id, name, timezone, closes_on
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
