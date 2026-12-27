-- The catalogue's tables (#765): categories, cards, recipe lines, prices at a point and the batches a
-- card reads its on-hand quantity and last price from. The catalogue's features add what they need.
-- An empty string stands for a null number. A query that takes a card's id trusts the API to have
-- checked the card is of the organisation, as the costs queries do.

-- name: ProductCategories :many
-- The organisation's product categories with how many cards each has: shown ones first, hidden
-- ones last, each group by name in any letter case.
SELECT c.id, c.name, c.is_active,
       (SELECT count(*) FROM products p WHERE p.category_id = c.id)::bigint AS products
FROM product_categories c
WHERE c.org_id = $1
ORDER BY c.is_active DESC, LOWER(c.name), c.id;

-- name: InsertProductCategory :one
INSERT INTO product_categories (id, org_id, name, is_active, created_at, updated_at)
VALUES (gen_random_uuid(), @org_id, @name, true, @now, @now)
RETURNING id;

-- name: Products :many
-- The organisation's cards, by name in any letter case.
SELECT id, category_id, name, base_unit, is_stored, is_sold,
       COALESCE(recipe_yield::text, '')::text AS recipe_yield,
       COALESCE(recipe_minutes::text, '')::text AS recipe_minutes, is_active
FROM products
WHERE org_id = $1
ORDER BY LOWER(name), id;

-- name: InsertProduct :one
INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, is_sold, is_active,
                      created_at, updated_at)
VALUES (gen_random_uuid(), @org_id, @category_id, @name, @base_unit, @is_stored, @is_sold, true,
        @now, @now)
RETURNING id;

-- name: RecipeLines :many
-- The lines of a card's recipe, each with the input's name and base unit, by the input's name.
SELECT l.id, l.input_product_id, i.name AS input_name, i.base_unit AS input_base_unit,
       l.quantity::text AS quantity
FROM recipe_lines l
JOIN products i ON i.id = l.input_product_id
WHERE l.product_id = $1
ORDER BY LOWER(i.name), l.id;

-- name: InsertRecipeLine :one
INSERT INTO recipe_lines (id, product_id, input_product_id, quantity, created_at, updated_at)
VALUES (gen_random_uuid(), @product_id, @input_product_id, @quantity::numeric, @now, @now)
RETURNING id;

-- name: DeleteRecipeLines :exec
-- A card's recipe lines, before they are saved anew.
DELETE FROM recipe_lines WHERE product_id = $1;

-- name: ProductPointPrices :many
-- Every price of a card at a point, both kinds, the latest first: the history.
SELECT id, kind, COALESCE(price::text, '')::text AS price, starts_on
FROM product_point_prices
WHERE product_id = @product_id AND point_id = @point_id
ORDER BY kind, starts_on DESC;

-- name: ProductPointPriceInForce :one
-- The row of a kind in force at a point on the day: the latest starts_on not after it. Its price
-- may be empty: no price from that day.
SELECT id, COALESCE(price::text, '')::text AS price, starts_on
FROM product_point_prices
WHERE product_id = @product_id AND point_id = @point_id AND kind = @kind AND starts_on <= @day
ORDER BY starts_on DESC
LIMIT 1;

-- name: UpsertProductPointPrice :one
-- A price from the day; a second change on the same day corrects that day's row.
INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at,
                                  updated_at)
VALUES (gen_random_uuid(), @product_id, @point_id, @kind, sqlc.narg(price)::numeric, @starts_on,
        @now, @now)
ON CONFLICT (product_id, point_id, kind, starts_on)
DO UPDATE SET price = EXCLUDED.price, updated_at = EXCLUDED.updated_at
RETURNING id;

-- name: StockBalancesOfProduct :many
-- A card's batches at every point, oldest first: the FIFO order.
SELECT id, point_id, unit_price::text AS unit_price, COALESCE(internal_price::text, '')::text AS internal_price,
       quantity::text AS quantity, last_in_at
FROM stock_balances
WHERE product_id = $1
ORDER BY point_id, created_at, id;

-- name: LastPrice :one
-- The last price of a card at a point: the unit price of the batch goods last came into. None when
-- the point never had it.
SELECT unit_price::text AS unit_price
FROM stock_balances
WHERE point_id = @point_id AND product_id = @product_id
ORDER BY last_in_at DESC, created_at DESC, id
LIMIT 1;
