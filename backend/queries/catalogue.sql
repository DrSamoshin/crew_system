-- The catalogue's tables (#765): categories, cards, recipe lines, prices at a point and the batches a
-- card reads its on-hand quantity and last price from. The catalogue's features add what they need.
-- An empty string stands for a null number. A query that takes a card's id trusts the API to have
-- checked the card is of the organisation, as the costs queries do. A deleted card (#1392) keeps its row only for the
-- history: no list, search, count of cards or write finds it. See docs/operations/catalog/products.md#rules.

-- name: ProductCategories :many
-- The organisation's product categories with how many cards each has: shown ones first, hidden
-- ones last, each group by name in any letter case.
SELECT c.id, c.name, c.is_active,
       (SELECT count(*) FROM products p WHERE p.category_id = c.id AND p.deleted_at IS NULL)::bigint AS products
FROM product_categories c
WHERE c.org_id = $1
ORDER BY c.is_active DESC, LOWER(c.name), c.id;

-- name: InsertProductCategory :one
INSERT INTO product_categories (id, org_id, name, is_active, created_at, updated_at)
VALUES (gen_random_uuid(), @org_id, @name, true, @now, @now)
RETURNING id;

-- name: Products :many
-- The organisation's cards with their category, by name in any letter case: filtered by a part of
-- the name (a LIKE pattern, escaped by the caller), a category and a mark; the shown ones, or
-- with only_hidden the hidden ones alone; only_consumable is the Consumables filter (#1104). points_sold counts the points working
-- today — from opens_on up to the day before closes_on — where an external price is in force today and
-- is not empty, today in each point's own timezone.
SELECT p.id, p.category_id, c.name AS category_name, p.name, p.base_unit, p.is_stored, p.is_sold,
       p.is_consumable,
       COALESCE(p.recipe_yield::text, '')::text AS recipe_yield, p.is_active,
       COALESCE(p.content_quantity::text, '')::text AS content_quantity,
       COALESCE(p.content_unit, '')::text AS content_unit, p.vat_rate,
       (SELECT count(*) FROM points pt
        WHERE pt.org_id = p.org_id
          AND pt.opens_on <= timezone(pt.timezone, @now::timestamptz)::date
          AND (pt.closes_on IS NULL OR pt.closes_on > timezone(pt.timezone, @now::timestamptz)::date)
          AND (SELECT pp.price FROM product_point_prices pp
               WHERE pp.product_id = p.id AND pp.point_id = pt.id AND pp.kind = 'external'
                 AND pp.starts_on <= timezone(pt.timezone, @now::timestamptz)::date
               ORDER BY pp.starts_on DESC LIMIT 1) IS NOT NULL)::bigint AS points_sold
FROM products p
JOIN product_categories c ON c.id = p.category_id
WHERE p.org_id = @org_id AND p.deleted_at IS NULL
  AND (sqlc.narg(name_like)::text IS NULL OR p.name ILIKE sqlc.narg(name_like)::text)
  AND (sqlc.narg(category_id)::uuid IS NULL OR p.category_id = sqlc.narg(category_id)::uuid)
  AND (NOT @only_stored::boolean OR p.is_stored)
  AND (NOT @only_sold::boolean OR p.is_sold)
  AND (NOT @only_consumable::boolean OR p.is_consumable)
  AND p.is_active <> @only_hidden::boolean
ORDER BY LOWER(p.name), p.id;

-- name: LockOrganisationCatalogue :one
-- The organisation, locked until the transaction ends, so two categories or two cards cannot take
-- one name at once. Not FOR UPDATE: whoever writes of a card holds the card and then, for the audit log, refers to the
-- organisation, while deleting holds the organisation and waits for the card; the two would wait on each other (#1392).
SELECT id FROM organisations WHERE id = $1 FOR NO KEY UPDATE;

-- name: ProductCategoryNameTaken :one
-- Whether another category of the organisation has the name, in any letter case.
SELECT EXISTS (
    SELECT 1 FROM product_categories
    WHERE org_id = @org_id AND LOWER(name) = LOWER(@name)
      AND (sqlc.narg(except_id)::uuid IS NULL OR id <> sqlc.narg(except_id)::uuid)
);

-- name: LockProductCategory :one
-- The category of the organisation, locked until the transaction ends, with how many cards it has.
SELECT c.id, c.name, c.is_active,
       (SELECT count(*) FROM products p WHERE p.category_id = c.id AND p.deleted_at IS NULL)::bigint AS products
FROM product_categories c
WHERE c.org_id = @org_id AND c.id = @id
FOR UPDATE OF c;

-- name: UpdateProductCategory :exec
UPDATE product_categories SET name = @name, is_active = @is_active, updated_at = @now WHERE id = @id;

-- name: DeleteProductCategory :exec
DELETE FROM product_categories WHERE id = $1;

-- name: ProductNameTaken :one
-- Whether another card of the organisation has the name, in any letter case; the name of a deleted one is free (#1392).
SELECT EXISTS (
    SELECT 1 FROM products
    WHERE org_id = @org_id AND LOWER(name) = LOWER(@name) AND deleted_at IS NULL
      AND (sqlc.narg(except_id)::uuid IS NULL OR id <> sqlc.narg(except_id)::uuid)
);

-- name: LockProduct :one
-- The card of the organisation, locked until the transaction ends, with its category's name and
-- whether it was used: in a recipe, as its output or an input, in a price, in stock, in an order or a request
-- (#812), or in what goes with a product (#1104); whether a point holds a balance of it, and whether an
-- open shipment carries it.
SELECT p.id, p.category_id, c.name AS category_name, p.name, p.base_unit, p.is_stored, p.is_sold,
       p.is_consumable,
       COALESCE(p.recipe_yield::text, '')::text AS recipe_yield, p.is_active,
       COALESCE(p.content_quantity::text, '')::text AS content_quantity,
       COALESCE(p.content_unit, '')::text AS content_unit, p.vat_rate,
       (EXISTS (SELECT 1 FROM recipe_lines l WHERE l.product_id = p.id OR l.input_product_id = p.id)
        OR EXISTS (SELECT 1 FROM product_point_prices pp WHERE pp.product_id = p.id)
        OR EXISTS (SELECT 1 FROM stock_balances b WHERE b.product_id = p.id)
        OR EXISTS (SELECT 1 FROM stock_movements m WHERE m.product_id = p.id)
        OR EXISTS (SELECT 1 FROM inventory_lines l WHERE l.product_id = p.id)
        OR EXISTS (SELECT 1 FROM order_lines l WHERE l.product_id = p.id)
        OR EXISTS (SELECT 1 FROM request_lines l WHERE l.product_id = p.id)
        OR EXISTS (SELECT 1 FROM product_consumables pc
                   WHERE pc.product_id = p.id OR pc.consumable_id = p.id))::boolean AS used,
       EXISTS (SELECT 1 FROM stock_balances b WHERE b.product_id = p.id
               GROUP BY b.point_id HAVING sum(b.quantity) <> 0)::boolean AS in_stock,
       EXISTS (SELECT 1 FROM shipment_lines l JOIN shipments s ON s.id = l.shipment_id
               WHERE l.product_id = p.id AND s.status IN ('ready', 'on_the_way'))::boolean AS shipped
FROM products p
JOIN product_categories c ON c.id = p.category_id
WHERE p.org_id = @org_id AND p.id = @id AND p.deleted_at IS NULL
FOR UPDATE OF p;

-- name: UpdateProduct :exec
-- What is inside one piece (#989) is set with the rest: null — not said. The Consumable mark (#1104) too,
-- and the rate of its sales (#1321): null while it follows the organisation's.
UPDATE products
SET category_id = @category_id, name = @name, base_unit = @base_unit, is_stored = @is_stored,
    is_sold = @is_sold, is_consumable = @is_consumable, is_active = @is_active,
    content_quantity = sqlc.narg(content_quantity)::numeric, content_unit = sqlc.narg(content_unit)::text,
    vat_rate = sqlc.narg(vat_rate)::numeric, updated_at = @now
WHERE id = @id;

-- name: ProductUses :many
-- Where a card is in use now (#1392), every place at once, which stops its deleting: a balance at a point, above zero or
-- below; the recipe of another card, and a product it goes with, hidden ones included; an open order; a restocking that
-- is not finished; a count that is not applied; a request that waits for an answer, an accepted one whose order was
-- cancelled included; a shipment that has not ended; and, as unsettled, a completed order whose latest shipment was
-- cancelled or not accepted and that still holds some of it that was not refunded. item_id is the card, order, count,
-- request or shipment; other_point is who asked for a request, or whom an order or a shipment is for. See
-- docs/operations/catalog/product.md#deleting-a-card.
WITH uses AS (
    SELECT 1 AS place, 'stock'::text AS kind, pt.id AS point_id, pt.name::text AS point_name, NULL::uuid AS item_id,
           ''::text AS name, 0::integer AS number, NULL::date AS day, ''::text AS order_type, ''::text AS customer,
           NULL::uuid AS other_point_id
    FROM stock_balances b
    JOIN points pt ON pt.id = b.point_id
    WHERE b.product_id = @product_id::uuid
    GROUP BY pt.id, pt.name
    HAVING sum(b.quantity) <> 0
    UNION ALL
    SELECT 2, 'recipe', NULL, '', p.id, p.name, 0, NULL, '', '', NULL
    FROM recipe_lines l
    JOIN products p ON p.id = l.product_id
    WHERE l.input_product_id = @product_id::uuid
    UNION ALL
    SELECT DISTINCT 3, 'goes_with', NULL::uuid, '', p.id, p.name, 0, NULL::date, '', '', NULL::uuid
    FROM product_consumables pc
    JOIN products p ON p.id = pc.product_id
    WHERE pc.consumable_id = @product_id::uuid
    UNION ALL
    SELECT 4, 'order', pt.id, pt.name, o.id, '', o.number, o.occurred_on, o.type, o.customer, o.customer_point_id
    FROM orders o
    JOIN points pt ON pt.id = o.point_id
    WHERE o.status IN ('open', 'assembled')
      AND EXISTS (SELECT 1 FROM order_lines l
                  WHERE l.order_id = o.id AND l.product_id = @product_id::uuid AND NOT l.is_refund)
    UNION ALL
    SELECT DISTINCT 5, 'restock', pt.id, pt.name, NULL::uuid, '', 0, NULL::date, '', '', NULL::uuid
    FROM restock_lines l
    JOIN restocks r ON r.id = l.restock_id
    JOIN points pt ON pt.id = r.point_id
    WHERE l.product_id = @product_id::uuid AND l.status IN ('waiting', 'requested', 'ordered')
    UNION ALL
    SELECT 6, 'count', pt.id, pt.name, i.id, '', 0, i.counted_on, '', '', NULL
    FROM inventories i
    JOIN points pt ON pt.id = i.point_id
    WHERE i.applied_at IS NULL
      AND EXISTS (SELECT 1 FROM inventory_lines l WHERE l.inventory_id = i.id AND l.product_id = @product_id::uuid)
    UNION ALL
    SELECT 7, 'request', pt.id, pt.name, r.id, '', 0, r.needed_on, '', r.customer, r.customer_point_id
    FROM requests r
    JOIN points pt ON pt.id = r.point_id
    WHERE (r.status = 'new'
           OR (r.status = 'accepted'
               AND NOT EXISTS (SELECT 1 FROM orders o WHERE o.request_id = r.id AND o.status <> 'cancelled')))
      AND EXISTS (SELECT 1 FROM request_lines l WHERE l.request_id = r.id AND l.product_id = @product_id::uuid)
    UNION ALL
    SELECT 8, 'shipment', pt.id, pt.name, s.id, '', o.number, o.occurred_on, o.type, o.customer, o.customer_point_id
    FROM shipments s
    JOIN orders o ON o.id = s.order_id
    JOIN points pt ON pt.id = s.point_id
    WHERE s.status IN ('ready', 'on_the_way')
      AND EXISTS (SELECT 1 FROM shipment_lines l WHERE l.shipment_id = s.id AND l.product_id = @product_id::uuid)
    UNION ALL
    SELECT 9, 'unsettled', pt.id, pt.name, o.id, '', o.number, o.occurred_on, o.type, o.customer, o.customer_point_id
    FROM orders o
    JOIN points pt ON pt.id = o.point_id
    JOIN LATERAL (SELECT s.status FROM shipments s WHERE s.order_id = o.id
                  ORDER BY s.created_at DESC, (s.status IN ('ready', 'on_the_way')) DESC, s.id DESC LIMIT 1) last ON true
    WHERE o.status = 'completed' AND last.status IN ('cancelled', 'not_accepted')
      AND EXISTS (SELECT 1 FROM order_lines l
                  WHERE l.order_id = o.id AND l.product_id = @product_id::uuid AND NOT l.is_refund
                    AND l.quantity > (SELECT COALESCE(sum(b.quantity), 0) FROM order_lines b
                                      WHERE b.original_line_id = l.id))
)
SELECT u.kind, u.point_id, u.point_name, u.item_id, u.name, u.number, u.day, u.order_type, u.customer, u.other_point_id,
       COALESCE(op.name, '')::text AS other_point_name
FROM uses u
LEFT JOIN points op ON op.id = u.other_point_id
ORDER BY u.place, LOWER(u.point_name), LOWER(u.name), u.day, u.number, u.item_id;

-- name: ProductInHistory :one
-- Whether the history holds a card (#1392): a movement, a batch, a count, an order, a request, a restocking, a shipment
-- or a price of any time. Its row then stays when it is deleted.
SELECT (EXISTS (SELECT 1 FROM stock_movements m WHERE m.product_id = @product_id::uuid)
        OR EXISTS (SELECT 1 FROM stock_balances b WHERE b.product_id = @product_id::uuid)
        OR EXISTS (SELECT 1 FROM inventory_lines l WHERE l.product_id = @product_id::uuid)
        OR EXISTS (SELECT 1 FROM order_lines l WHERE l.product_id = @product_id::uuid)
        OR EXISTS (SELECT 1 FROM request_lines l WHERE l.product_id = @product_id::uuid)
        OR EXISTS (SELECT 1 FROM restock_lines l WHERE l.product_id = @product_id::uuid)
        OR EXISTS (SELECT 1 FROM shipment_lines l WHERE l.product_id = @product_id::uuid)
        OR EXISTS (SELECT 1 FROM product_point_prices pp WHERE pp.product_id = @product_id::uuid))::boolean AS held;

-- name: MarkProductDeleted :exec
-- A card that the history holds, deleted (#1392): its recipe is gone with it.
UPDATE products
SET deleted_at = @now, recipe_yield = NULL, recipe_minutes = NULL, updated_at = @now
WHERE id = @id;

-- name: DeleteProductLimits :many
-- The limits of a card at every point, deleted with it (#1392).
DELETE FROM stock_limits WHERE product_id = @product_id
RETURNING id, point_id, minimum::text AS minimum, up_to::text AS up_to;

-- name: OpenCountsOfCategory :many
-- The counts of a category that are not applied, by the point's name (#1392): while there is one the category is not
-- deleted. See docs/operations/catalog/product-categories.md.
SELECT i.id, i.point_id, pt.name AS point_name, i.counted_on
FROM inventories i
JOIN points pt ON pt.id = i.point_id
WHERE i.category_id = @category_id::uuid AND i.applied_at IS NULL
ORDER BY LOWER(pt.name), i.counted_on, i.id;

-- name: LeaveCategoryNameOnCounts :many
-- The past counts of a category that is deleted keep its name in place of it (#1392). See
-- docs/operations/stock/inventories.md#inventories.
UPDATE inventories SET category_id = NULL, category_name = @name::text, updated_at = @now
WHERE category_id = @category_id::uuid
RETURNING id;

-- name: LeaveDeletedProductsWithoutCategory :many
-- The deleted cards of a category that is deleted are left without one (#1392).
UPDATE products SET category_id = NULL, updated_at = @now
WHERE category_id = @category_id::uuid AND deleted_at IS NOT NULL
RETURNING id;

-- name: DeleteProduct :exec
-- A card that the history does not hold, removed from the table.
DELETE FROM products WHERE id = $1;

-- name: InsertProduct :one
INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, is_sold, is_consumable, is_active,
                      content_quantity, content_unit, vat_rate, created_at, updated_at)
VALUES (gen_random_uuid(), @org_id, @category_id, @name, @base_unit, @is_stored, @is_sold, @is_consumable,
        true, sqlc.narg(content_quantity)::numeric, sqlc.narg(content_unit)::text,
        sqlc.narg(vat_rate)::numeric, @now, @now)
RETURNING id;

-- name: ProductRecipe :one
-- A card of the organisation with how much its recipe makes and the minutes it takes; both empty
-- without a recipe.
SELECT id, name, base_unit, COALESCE(recipe_yield::text, '')::text AS recipe_yield,
       COALESCE(recipe_minutes::text, '')::text AS recipe_minutes
FROM products
WHERE org_id = @org_id AND id = @id AND deleted_at IS NULL;

-- name: RecipeLines :many
-- The lines of a card's recipe, each with the input's name and base unit, by the input's name.
SELECT l.id, l.input_product_id, i.name AS input_name, i.base_unit AS input_base_unit,
       l.quantity::text AS quantity
FROM recipe_lines l
JOIN products i ON i.id = l.input_product_id
WHERE l.product_id = $1
ORDER BY LOWER(i.name), l.id;

-- name: RecipeInputs :many
-- The cards of the organisation among the ids, with their unit and whether they are ingredients.
SELECT id, name, base_unit, is_stored
FROM products
WHERE org_id = @org_id AND id = ANY(@ids::uuid[]) AND deleted_at IS NULL;

-- name: RecipeReaches :one
-- Whether the card is among the inputs' own inputs, at any depth through their recipes: a recipe
-- of the card with these inputs would contain its own output.
WITH RECURSIVE reach (id) AS (
    SELECT l.input_product_id FROM recipe_lines l WHERE l.product_id = ANY(@inputs::uuid[])
    UNION
    SELECT l.input_product_id FROM recipe_lines l JOIN reach r ON l.product_id = r.id
)
SELECT EXISTS (SELECT 1 FROM reach WHERE reach.id = @product_id::uuid)::boolean;

-- name: SetRecipe :exec
-- How much a card's recipe makes and the minutes it takes; both null without a recipe.
UPDATE products
SET recipe_yield = sqlc.narg(recipe_yield)::numeric, recipe_minutes = sqlc.narg(recipe_minutes)::numeric,
    updated_at = @now
WHERE id = @id;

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

-- name: ProductPointPriceOn :one
-- The row of a kind at a point that starts on the day, locked until the transaction ends: a second
-- change on the same day corrects it.
SELECT id, COALESCE(price::text, '')::text AS price
FROM product_point_prices
WHERE product_id = @product_id AND point_id = @point_id AND kind = @kind AND starts_on = @starts_on
FOR UPDATE;

-- name: InsertProductPointPrice :one
INSERT INTO product_point_prices (id, product_id, point_id, kind, price, starts_on, created_at,
                                  updated_at)
VALUES (gen_random_uuid(), @product_id, @point_id, @kind, sqlc.narg(price)::numeric, @starts_on,
        @now, @now)
RETURNING id;

-- name: CorrectProductPointPrice :exec
UPDATE product_point_prices SET price = sqlc.narg(price)::numeric, updated_at = @now WHERE id = @id;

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

-- name: ProductCard :one
-- A card of the organisation as the list answers it (#770): its category, marks, unit, how much its
-- recipe makes and at how many points an external price is in force today, as in Products, with the
-- minutes its recipe takes.
SELECT p.id, p.category_id, c.name AS category_name, p.name, p.base_unit, p.is_stored, p.is_sold,
       p.is_consumable,
       COALESCE(p.recipe_yield::text, '')::text AS recipe_yield,
       COALESCE(p.recipe_minutes::text, '')::text AS recipe_minutes, p.is_active,
       COALESCE(p.content_quantity::text, '')::text AS content_quantity,
       COALESCE(p.content_unit, '')::text AS content_unit, p.vat_rate,
       (SELECT count(*) FROM points pt
        WHERE pt.org_id = p.org_id
          AND pt.opens_on <= timezone(pt.timezone, @now::timestamptz)::date
          AND (pt.closes_on IS NULL OR pt.closes_on > timezone(pt.timezone, @now::timestamptz)::date)
          AND (SELECT pp.price FROM product_point_prices pp
               WHERE pp.product_id = p.id AND pp.point_id = pt.id AND pp.kind = 'external'
                 AND pp.starts_on <= timezone(pt.timezone, @now::timestamptz)::date
               ORDER BY pp.starts_on DESC LIMIT 1) IS NOT NULL)::bigint AS points_sold
FROM products p
JOIN product_categories c ON c.id = p.category_id
WHERE p.org_id = @org_id AND p.id = @id AND p.deleted_at IS NULL;

-- name: ProductOnHand :one
-- How much of a card is on hand at all points together, in its base unit, and at how many points
-- its balance is not zero.
SELECT COALESCE(sum(quantity), 0)::text AS quantity,
       (SELECT count(*) FROM (SELECT point_id FROM stock_balances b2 WHERE b2.product_id = @product_id
                              GROUP BY point_id HAVING sum(b2.quantity) <> 0) held)::bigint AS points
FROM stock_balances
WHERE product_id = @product_id;

-- name: ProductGoesInto :many
-- The cards whose recipe takes the card, hidden ones among them, each with its category's name (#1246),
-- by name in any letter case.
SELECT p.id, p.name, c.name AS category_name, p.is_active
FROM recipe_lines l
JOIN products p ON p.id = l.product_id
JOIN product_categories c ON c.id = p.category_id
WHERE l.input_product_id = $1
ORDER BY LOWER(p.name), p.id;

-- name: ProductGoesWith :many
-- The products a consumable goes with, for any type of order, hidden ones among them, each with its
-- category's name (#1246), by name in any letter case (#1104). See
-- docs/operations/catalog/consumables.md#what-goes-with-a-product-is-said-on-its-card.
SELECT p.id, p.name, c.name AS category_name, p.is_active
FROM product_consumables pc
JOIN products p ON p.id = pc.product_id
JOIN product_categories c ON c.id = p.category_id
WHERE pc.consumable_id = $1
GROUP BY p.id, p.name, c.name, p.is_active
ORDER BY LOWER(p.name), p.id;

-- name: RecipeTree :many
-- Every line of the cards' recipes and of the recipes of their inputs, at any depth: the output with how
-- much its recipe makes and the minutes it takes, the input with its name and unit, and the quantity
-- for the whole yield.
WITH RECURSIVE tree (product_id) AS (
    SELECT unnest(@ids::uuid[])
    UNION
    SELECT l.input_product_id FROM recipe_lines l JOIN tree t ON l.product_id = t.product_id
)
SELECT l.product_id, o.name AS product_name, o.recipe_yield::text AS recipe_yield,
       COALESCE(o.recipe_minutes::text, '')::text AS recipe_minutes,
       l.input_product_id, i.name AS input_name, i.base_unit AS input_base_unit,
       l.quantity::text AS quantity
FROM tree t
JOIN recipe_lines l ON l.product_id = t.product_id
JOIN products o ON o.id = l.product_id
JOIN products i ON i.id = l.input_product_id
ORDER BY l.product_id, LOWER(i.name), l.id;

-- name: LastPrices :many
-- The last price at a point of each of the cards that the point ever had: the unit price of the batch
-- goods last came into, as in LastPrice, and the internal price that batch carries, empty when none.
SELECT DISTINCT ON (product_id) product_id, unit_price::text AS unit_price,
       COALESCE(internal_price::text, '')::text AS internal_price
FROM stock_balances
WHERE point_id = @point_id AND product_id = ANY(@ids::uuid[])
ORDER BY product_id, last_in_at DESC, created_at DESC, id;

-- name: InternalPricesInForce :many
-- The internal price in force at a point on the day of each of the cards: the row with the latest
-- starts_on not after it. Its price is empty when there is no price from that day.
SELECT DISTINCT ON (product_id) product_id, COALESCE(price::text, '')::text AS price
FROM product_point_prices
WHERE point_id = @point_id AND kind = 'internal' AND product_id = ANY(@ids::uuid[]) AND starts_on <= @day
ORDER BY product_id, starts_on DESC;

-- name: PricedPoints :many
-- The points where a card has any row of a price, with their timezones, by name (#845).
SELECT DISTINCT p.id, p.name, p.timezone
FROM product_point_prices pp
JOIN points p ON p.id = pp.point_id
WHERE pp.product_id = @product_id
ORDER BY p.name, p.id;

-- name: LastCameMade :one
-- Whether a card last came to a point from an order to stock of that point (#847): its latest arrival
-- there that was not cancelled, a count's surplus left out, is what an order made. What a conversion brought
-- in is an arrival that was not made (#995): the card then costs its last price.
SELECT COALESCE((
  SELECT m.type = 'made'
  FROM stock_movements m
  WHERE m.point_id = @point_id AND m.product_id = @product_id AND m.quantity > 0 AND m.cancels_id IS NULL
    AND m.type IN ('supply', 'opening', 'made', 'transfer_in', 'converted_in')
    AND NOT EXISTS (SELECT 1 FROM stock_movements c WHERE c.cancels_id = m.id)
  ORDER BY m.created_at DESC, m.id DESC
  LIMIT 1
), false)::boolean AS made;

-- name: ProductConsumableLines :many
-- What goes with a product (#1106): each consumable for a type of order with its name and base unit, by
-- the type of order as the card lists them, then the consumable's name. See
-- docs/operations/catalog/consumables.md#what-goes-with-a-product-is-said-on-its-card.
SELECT pc.id, pc.order_type, pc.consumable_id, c.name AS consumable_name, c.base_unit AS consumable_base_unit,
       pc.quantity::text AS quantity
FROM product_consumables pc
JOIN products c ON c.id = pc.consumable_id
WHERE pc.product_id = $1
ORDER BY array_position(ARRAY['on_site', 'takeaway', 'delivery', 'to_stock']::text[], pc.order_type::text),
         LOWER(c.name), pc.id;

-- name: DeleteProductConsumables :exec
-- What goes with a product, before it is saved anew.
DELETE FROM product_consumables WHERE product_id = $1;

-- name: InsertProductConsumable :one
INSERT INTO product_consumables (id, product_id, order_type, consumable_id, quantity, created_at, updated_at)
VALUES (gen_random_uuid(), @product_id, @order_type, @consumable_id, @quantity::numeric, @now, @now)
RETURNING id;

-- name: ConsumableCards :many
-- The cards of the organisation among the ids, with whether they are consumables.
SELECT id, is_consumable
FROM products
WHERE org_id = @org_id AND id = ANY(@ids::uuid[]) AND deleted_at IS NULL;

-- name: CardIsProduct :one
-- Whether the card of the organisation has the Product mark (#1106).
SELECT is_sold FROM products WHERE org_id = @org_id AND id = @id AND deleted_at IS NULL;
