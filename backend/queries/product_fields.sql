-- The fields a category gives its products (#1332): the organisation's fields, which a category has and in
-- what order, the values to choose from and the values of the products. A query that takes the id of a
-- category, a field or a value to choose trusts the API to have checked that it is of the organisation. An
-- empty string stands for a null unit or number. See docs/operations/catalog/product-fields.md.

-- name: ProductCategory :one
-- A category of the organisation with how many cards it has, hidden ones among them.
SELECT c.id, c.name, c.is_active,
       (SELECT count(*) FROM products p WHERE p.category_id = c.id AND p.deleted_at IS NULL)::bigint AS products
FROM product_categories c
WHERE c.org_id = @org_id AND c.id = @id;

-- name: CategoryFields :many
-- The fields of a category in its order, each with in how many of its cards that are not hidden it is
-- filled in.
SELECT f.id, f.name, f.kind, COALESCE(f.unit, '')::text AS unit,
       (SELECT count(DISTINCT v.product_id) FROM product_field_values v
        JOIN products p ON p.id = v.product_id
        WHERE v.field_id = f.id AND p.category_id = cf.category_id AND p.is_active)::bigint AS filled
FROM category_fields cf
JOIN product_fields f ON f.id = cf.field_id
WHERE cf.category_id = $1
ORDER BY cf.position, LOWER(f.name), f.id;

-- name: CategoryProducts :many
-- The cards of a category without the hidden ones, by name in any letter case: what is inside one piece and
-- how much is on hand at all points together, and whether it stands in a recipe.
SELECT p.id, p.name, p.base_unit, p.is_stored, p.is_sold,
       COALESCE(p.content_quantity::text, '')::text AS content_quantity,
       COALESCE(p.content_unit, '')::text AS content_unit,
       (SELECT COALESCE(sum(b.quantity), 0) FROM stock_balances b WHERE b.product_id = p.id)::text AS on_hand,
       EXISTS (SELECT 1 FROM recipe_lines l WHERE l.input_product_id = p.id)::boolean AS in_recipe
FROM products p
WHERE p.category_id = $1 AND p.is_active AND p.deleted_at IS NULL
ORDER BY LOWER(p.name), p.id;

-- name: FilledFields :many
-- What each of the cards has in the fields of its category, in the order of the category, the values of one
-- field by name; what is kept unseen is left out.
SELECT v.product_id, v.field_id, f.kind, COALESCE(f.unit, '')::text AS unit, v.option_id,
       COALESCE(o.name, '')::text AS option_name, COALESCE(v.number::text, '')::text AS number
FROM product_field_values v
JOIN products p ON p.id = v.product_id
JOIN category_fields cf ON cf.field_id = v.field_id AND cf.category_id = p.category_id
JOIN product_fields f ON f.id = v.field_id
LEFT JOIN product_field_options o ON o.id = v.option_id
WHERE v.product_id = ANY(@product_ids::uuid[])
ORDER BY v.product_id, cf.position, LOWER(f.name), f.id, LOWER(o.name), v.id;

-- name: FieldsOfCategories :many
-- The fields of each of the categories, in the order of the category.
SELECT cf.category_id, f.id, f.name, f.kind, COALESCE(f.unit, '')::text AS unit
FROM category_fields cf
JOIN product_fields f ON f.id = cf.field_id
WHERE cf.category_id = ANY(@category_ids::uuid[])
ORDER BY cf.category_id, cf.position, LOWER(f.name), f.id;

-- name: ProductFields :many
-- The fields of the organisation by name in any letter case, each with how many cards have a value of it,
-- hidden cards and values not seen among them.
SELECT f.id, f.name, f.kind, COALESCE(f.unit, '')::text AS unit,
       (SELECT count(DISTINCT v.product_id) FROM product_field_values v WHERE v.field_id = f.id)::bigint AS products
FROM product_fields f
WHERE f.org_id = $1
ORDER BY LOWER(f.name), f.id;

-- name: ProductField :one
SELECT f.id, f.name, f.kind, COALESCE(f.unit, '')::text AS unit,
       (SELECT count(DISTINCT v.product_id) FROM product_field_values v WHERE v.field_id = f.id)::bigint AS products
FROM product_fields f
WHERE f.org_id = @org_id AND f.id = @id;

-- name: LockProductField :one
-- The field of the organisation, locked until the transaction ends, with how many cards have a value of it.
SELECT f.id, f.name, f.kind, COALESCE(f.unit, '')::text AS unit,
       (SELECT count(DISTINCT v.product_id) FROM product_field_values v WHERE v.field_id = f.id)::bigint AS products
FROM product_fields f
WHERE f.org_id = @org_id AND f.id = @id
FOR UPDATE OF f;

-- name: FieldCategories :many
-- The categories that have each of the fields, by name in any letter case.
SELECT cf.field_id, c.id, c.name
FROM category_fields cf
JOIN product_categories c ON c.id = cf.category_id
WHERE cf.field_id = ANY(@field_ids::uuid[])
ORDER BY LOWER(c.name), c.id;

-- name: FieldOptions :many
-- The values to choose from of each of the fields, by name in any letter case, with how many cards have it.
SELECT o.field_id, o.id, o.name,
       (SELECT count(DISTINCT v.product_id) FROM product_field_values v WHERE v.option_id = o.id)::bigint AS products
FROM product_field_options o
WHERE o.field_id = ANY(@field_ids::uuid[])
ORDER BY LOWER(o.name), o.id;

-- name: FieldNumbers :many
-- The least and the greatest number of each of the fields that has one.
SELECT v.field_id, min(v.number)::text AS least, max(v.number)::text AS greatest
FROM product_field_values v
WHERE v.field_id = ANY(@field_ids::uuid[]) AND v.number IS NOT NULL
GROUP BY v.field_id;

-- name: ProductFieldNameTaken :one
-- Whether another field of the organisation has the name, in any letter case.
SELECT EXISTS (
    SELECT 1 FROM product_fields
    WHERE org_id = @org_id AND LOWER(name) = LOWER(@name)
      AND (sqlc.narg(except_id)::uuid IS NULL OR id <> sqlc.narg(except_id)::uuid)
);

-- name: InsertProductField :one
INSERT INTO product_fields (id, org_id, name, kind, unit, created_at, updated_at)
VALUES (gen_random_uuid(), @org_id, @name, @kind, sqlc.narg(unit)::text, @now, @now)
RETURNING id;

-- name: RenameProductField :exec
UPDATE product_fields SET name = @name, updated_at = @now WHERE id = @id;

-- name: DeleteProductField :exec
DELETE FROM product_fields WHERE id = $1;

-- name: CategoryFieldRows :many
-- Which fields a category has, in its order.
SELECT cf.id, cf.field_id, cf.position
FROM category_fields cf
JOIN product_fields f ON f.id = cf.field_id
WHERE cf.category_id = $1
ORDER BY cf.position, LOWER(f.name), f.id;

-- name: FieldCategoryRows :many
-- Which categories have a field.
SELECT id, category_id, position FROM category_fields WHERE field_id = $1 ORDER BY id;

-- name: InsertCategoryField :one
INSERT INTO category_fields (id, category_id, field_id, position, created_at, updated_at)
VALUES (gen_random_uuid(), @category_id, @field_id, @position, @now, @now)
RETURNING id;

-- name: MoveCategoryField :exec
UPDATE category_fields SET position = @position, updated_at = @now WHERE id = @id;

-- name: DeleteCategoryField :exec
DELETE FROM category_fields WHERE id = $1;

-- name: ProductFieldOptionByName :one
-- The value of a field with the name, in any letter case, with how many cards have it.
SELECT o.id, o.name,
       (SELECT count(DISTINCT v.product_id) FROM product_field_values v WHERE v.option_id = o.id)::bigint AS products
FROM product_field_options o
WHERE o.field_id = @field_id AND LOWER(o.name) = LOWER(@name);

-- name: LockProductFieldOption :one
-- The value of a field, locked until the transaction ends, with how many cards have it.
SELECT o.id, o.name,
       (SELECT count(DISTINCT v.product_id) FROM product_field_values v WHERE v.option_id = o.id)::bigint AS products
FROM product_field_options o
WHERE o.field_id = @field_id AND o.id = @id
FOR UPDATE OF o;

-- name: InsertProductFieldOption :one
INSERT INTO product_field_options (id, field_id, name, created_at, updated_at)
VALUES (gen_random_uuid(), @field_id, @name, @now, @now)
RETURNING id;

-- name: RenameProductFieldOption :exec
UPDATE product_field_options SET name = @name, updated_at = @now WHERE id = @id;

-- name: DeleteProductFieldOption :exec
DELETE FROM product_field_options WHERE id = $1;

-- name: ProductFieldOptionValues :many
-- The cards that have a value, each with whether it has the other value of the field as well.
SELECT v.id, v.product_id,
       EXISTS (SELECT 1 FROM product_field_values w
               WHERE w.product_id = v.product_id AND w.option_id = @other_id::uuid)::boolean AS has_other
FROM product_field_values v
WHERE v.option_id = @option_id::uuid
ORDER BY v.id;

-- name: ReplaceProductFieldValue :exec
UPDATE product_field_values SET option_id = @option_id::uuid, updated_at = @now WHERE id = @id;

-- name: TakeOffProductFieldOption :many
-- Takes a value off every card that has it, hidden cards and values not seen among them.
DELETE FROM product_field_values WHERE option_id = @option_id::uuid
RETURNING id, product_id;

-- name: DeleteProductFieldValue :exec
DELETE FROM product_field_values WHERE id = $1;

-- name: ProductFieldValues :many
-- Every value of a card, those of fields its category has not among them.
SELECT id, field_id, option_id, COALESCE(number::text, '')::text AS number
FROM product_field_values
WHERE product_id = $1
ORDER BY id;

-- name: ProductCardFields :many
-- The fields of a card's category in its order, then those the category has not and the card keeps a value of.
SELECT f.id, f.name, f.kind, COALESCE(f.unit, '')::text AS unit, (cf.id IS NOT NULL)::boolean AS in_category
FROM product_fields f
LEFT JOIN category_fields cf ON cf.field_id = f.id AND cf.category_id = @category_id
WHERE cf.id IS NOT NULL
   OR EXISTS (SELECT 1 FROM product_field_values v WHERE v.field_id = f.id AND v.product_id = @product_id)
ORDER BY cf.position NULLS LAST, LOWER(f.name), f.id;

-- name: ProductCardValues :many
-- Every value of a card with its name, by name in any letter case.
SELECT v.field_id, v.option_id, COALESCE(o.name, '')::text AS option_name, COALESCE(v.number::text, '')::text AS number
FROM product_field_values v
LEFT JOIN product_field_options o ON o.id = v.option_id
WHERE v.product_id = $1
ORDER BY LOWER(o.name), v.id;

-- name: InsertProductFieldValue :one
INSERT INTO product_field_values (id, product_id, field_id, option_id, number, created_at, updated_at)
VALUES (gen_random_uuid(), @product_id, @field_id, sqlc.narg(option_id)::uuid, sqlc.narg(number)::numeric, @now, @now)
RETURNING id;
