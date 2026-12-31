-- What whoever works with a point's stock reads without catalog.view or points.view (#778).
-- See docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.

-- name: StockPoints :many
-- The organisation's points with their timezone, closing date and whether they work with "to stock" and
-- with "shipment" (#937), by name in any letter case.
SELECT id, name, timezone, closes_on, orders_to_stock, orders_shipment
FROM points
WHERE org_id = @org_id
ORDER BY LOWER(name), id;

-- name: StockCards :many
-- The organisation's shown ingredients, and consumables with the consumables feature (#1105): what can
-- be in stock, with its category and unit, by name in any letter case.
SELECT p.id, p.name, p.category_id, c.name AS category_name, p.base_unit,
       (p.recipe_yield IS NOT NULL AND EXISTS (SELECT 1 FROM recipe_lines l WHERE l.product_id = p.id))::boolean
           AS has_recipe
FROM products p
JOIN product_categories c ON c.id = p.category_id
WHERE p.org_id = @org_id AND (p.is_stored OR (@consumables::boolean AND p.is_consumable)) AND p.is_active
ORDER BY LOWER(p.name), p.id;

-- name: StockCategories :many
-- The organisation's shown categories that hold a shown ingredient, by name in any letter case: what a
-- count of one category is chosen from (#880); a shown consumable too with the consumables feature (#1105).
SELECT c.id, c.name
FROM product_categories c
WHERE c.org_id = @org_id AND c.is_active
  AND EXISTS (SELECT 1 FROM products p
              WHERE p.org_id = @org_id AND p.category_id = c.id
                AND (p.is_stored OR (@consumables::boolean AND p.is_consumable)) AND p.is_active)
ORDER BY LOWER(c.name), c.id;

-- name: InsertStockMovement :one
-- A movement, append-only (#777): every change to a balance writes one. See
-- docs/operations/stock/stock-movements.md.
INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, internal_amount, made_amount,
                             vat_amount, made_vat_amount, vat_rate, user_id, inventory_id, cancels_id, order_id, shipment_id, converts_id, restock_line_id, occurred_on,
                             created_at)
VALUES (gen_random_uuid(), @point_id, @product_id, @type, @quantity::numeric, @amount::numeric,
        @internal_amount::numeric, sqlc.narg(made_amount)::numeric,
        @vat_amount::numeric, @made_vat_amount::numeric, sqlc.narg(vat_rate)::numeric, sqlc.narg(user_id)::uuid, sqlc.narg(inventory_id)::uuid, sqlc.narg(cancels_id)::uuid,
        sqlc.narg(order_id)::uuid, sqlc.narg(shipment_id)::uuid, sqlc.narg(converts_id)::uuid,
        sqlc.narg(restock_line_id)::uuid, @occurred_on, @now)
RETURNING id;

-- name: LockBatches :many
-- A product's batches at a point, oldest first by when they were created — the FIFO order — locked
-- until the transaction ends (#779). See docs/operations/stock/stock-balances.md.
SELECT id, unit_price::text AS unit_price, COALESCE(internal_price::text, '')::text AS internal_price,
       quantity::text AS quantity, last_in_at, is_internal,
       COALESCE(made_price::text, '')::text AS made_price, unit_vat::text AS unit_vat, made_vat::text AS made_vat,
       -- The day of the goods it was created with, whenever they were entered: the movement of the same moment.
       COALESCE((SELECT min(m.occurred_on) FROM stock_movements m WHERE m.point_id = b.point_id
                 AND m.product_id = b.product_id AND m.created_at = b.created_at), b.created_at::date)::date AS came_on
FROM stock_balances b
WHERE b.point_id = @point_id AND b.product_id = @product_id
ORDER BY created_at, id
FOR UPDATE OF b;

-- name: InsertBatch :one
-- A batch of goods from an own point is is_internal (#1149), apart from the point's own goods at the same price;
-- made_price is what a base unit of them really cost the point that made it, null when not known (#1313). The point's
-- own goods made or converted of such goods have it too, where it differs from their price (#1336). unit_vat and
-- made_vat are the VAT in the two prices, none when not given (#1320).
INSERT INTO stock_balances (id, point_id, product_id, unit_price, internal_price, is_internal, made_price, unit_vat,
                            made_vat, quantity, last_in_at, created_at, updated_at)
VALUES (gen_random_uuid(), @point_id, @product_id, @unit_price::numeric, sqlc.narg(internal_price)::numeric,
        @is_internal, sqlc.narg(made_price)::numeric, COALESCE(sqlc.narg(unit_vat)::numeric, 0),
        COALESCE(sqlc.narg(made_vat)::numeric, 0), @quantity::numeric, @now, @now, @now)
-- Two first arrivals, or two first deductions, at once: the second tops up the batch the first made.
ON CONFLICT (point_id, product_id, unit_price, internal_price, is_internal, made_price, unit_vat, made_vat)
DO UPDATE SET quantity = stock_balances.quantity + EXCLUDED.quantity, last_in_at = EXCLUDED.last_in_at,
              updated_at = EXCLUDED.updated_at
RETURNING id;

-- name: TopUpBatch :exec
-- Goods come into a batch: one statement adds them and marks the arrival.
UPDATE stock_balances
SET quantity = quantity + @quantity::numeric, last_in_at = @now, updated_at = @now
WHERE id = @id;

-- name: RepriceBatch :exec
-- A supply into a negative batch: it pays the debt at its own price, and the batch takes that price; it is the
-- point's own goods (#1149), with what they really cost when they were converted of goods from own points (#1336), and
-- the VAT in both (#1320).
UPDATE stock_balances
SET unit_price = @unit_price::numeric, internal_price = sqlc.narg(internal_price)::numeric,
    quantity = quantity + @quantity::numeric, is_internal = false,
    made_price = sqlc.narg(made_price)::numeric, unit_vat = @unit_vat::numeric, made_vat = @made_vat::numeric,
    last_in_at = @now, updated_at = @now
WHERE id = @id;

-- name: TakeFromBatch :exec
-- Goods leave a batch: one statement takes them.
UPDATE stock_balances SET quantity = quantity - @quantity::numeric, updated_at = @now WHERE id = @id;

-- name: DeleteBatch :exec
DELETE FROM stock_balances WHERE id = $1;

-- name: LastCountDay :one
-- The day of the product's last applied count at the point; null when it was never counted there.
SELECT max(i.counted_on)::date AS counted_on
FROM inventories i
JOIN inventory_lines l ON l.inventory_id = i.id
WHERE i.point_id = @point_id AND l.product_id = @product_id AND i.applied_at IS NOT NULL;

-- name: StockLastPrice :one
-- The last price of a product at a point: the unit price of the batch goods last came into.
SELECT unit_price::text AS unit_price
FROM stock_balances
WHERE point_id = @point_id AND product_id = @product_id AND last_in_at > '0001-01-02'
-- Ties go to the batch created last, as the walk keeps it (#779).
ORDER BY last_in_at DESC, created_at DESC, id DESC
LIMIT 1;

-- name: StockProduct :one
-- A card of the organisation as a supply reads it (#780): its name, unit and whether it is an
-- ingredient; a conversion also whether it is shown (#994); whether it is a consumable (#1105).
SELECT id, name, base_unit, is_stored, is_active, is_consumable
FROM products WHERE org_id = @org_id AND id = @id;

-- name: LockSupply :one
-- A supply — its movement — at the point, with its cancellation if any, locked until the transaction
-- ends.
SELECT m.id, m.product_id, m.quantity::text AS quantity, m.amount::text AS amount, m.occurred_on, m.created_at,
       m.user_id, c.created_at AS cancelled_at, c.user_id AS cancelled_by, m.restock_line_id,
       m.vat_amount::text AS vat_amount, COALESCE(m.vat_rate::text, '')::text AS vat_rate
FROM stock_movements m
LEFT JOIN stock_movements c ON c.cancels_id = m.id
WHERE m.id = @id AND m.point_id = @point_id AND m.type = 'supply'
FOR UPDATE OF m;

-- name: CountedSince :one
-- Whether the product was counted at the point since a supply: a count applied after it was entered,
-- for its day or later.
SELECT EXISTS (
  SELECT 1 FROM inventories i JOIN inventory_lines l ON l.inventory_id = i.id
  WHERE i.point_id = @point_id AND l.product_id = @product_id AND i.applied_at IS NOT NULL
    AND i.counted_on >= @day AND i.applied_at > @since
);

-- name: PreviousArrival :one
-- When goods last came at a price into the product's stock at the point, leaving out one movement and
-- whatever was cancelled: the arrival before a cancelled supply. What a conversion brought in is an arrival
-- too (#995). A movement's price is read from its
-- amount: its quantity times the price, within what rounding the price to six decimals and the amount
-- to four can move it. Batches at one price may differ by what they really cost (#1336) and by the VAT in both (#1320),
-- read the same way; a VAT is rounded twice, after the price and after itself, so it may be off by twice as much.
SELECT max(m.created_at)::timestamptz AS last_in
FROM stock_movements m
WHERE m.point_id = @point_id AND m.product_id = @product_id AND m.id <> @excluded AND m.quantity > 0
  AND m.type IN ('supply', 'opening', 'inventory', 'made', 'transfer_in', 'converted_in')
  AND abs((m.quantity * sqlc.arg(unit_price)::numeric) - m.amount) <= (m.quantity * 0.0000005) + 0.00005
  AND ((sqlc.narg(made_price)::numeric IS NULL AND m.made_amount IS NULL)
       OR abs((m.quantity * sqlc.narg(made_price)::numeric) - m.made_amount) <= (m.quantity * 0.0000005) + 0.00005)
  AND abs((m.quantity * @unit_vat::numeric) - m.vat_amount) <= (m.quantity * 0.000001) + 0.0001
  AND abs((m.quantity * @made_vat::numeric) - m.made_vat_amount) <= (m.quantity * 0.000001) + 0.0001
  AND NOT EXISTS (SELECT 1 FROM stock_movements c WHERE c.cancels_id = m.id);

-- name: SetBatchLastIn :exec
UPDATE stock_balances SET last_in_at = @last_in, updated_at = @now WHERE id = @id;

-- name: LatestArrival :one
-- The latest arrival of the product at the point, leaving out one movement and whatever was cancelled; a
-- conversion's included (#995); whether it brought goods from an own point (#1149) and what they really cost,
-- empty when not known (#1313). Goods from own points at no price have no internal_amount: a receipt that keeps what
-- they really cost, or a count's surplus at a zero sum, is of such goods; what was made or converted of them is the
-- point's own (#1336). With the VAT in both amounts (#1320).
SELECT m.created_at, m.quantity::text AS quantity, m.amount::text AS amount,
       (m.internal_amount <> 0 OR (m.made_amount IS NOT NULL
         AND (m.type = 'transfer_in' OR (m.type = 'inventory' AND m.amount = 0))))::boolean AS from_point,
       COALESCE(m.made_amount::text, '')::text AS made_amount, m.vat_amount::text AS vat_amount,
       m.made_vat_amount::text AS made_vat_amount, COALESCE(m.vat_rate::text, '')::text AS vat_rate
FROM stock_movements m
WHERE m.point_id = @point_id AND m.product_id = @product_id AND m.id <> @excluded AND m.quantity > 0
  AND m.type IN ('supply', 'opening', 'inventory', 'made', 'transfer_in', 'converted_in')
  AND NOT EXISTS (SELECT 1 FROM stock_movements c WHERE c.cancels_id = m.id)
ORDER BY m.created_at DESC, m.id DESC
LIMIT 1;

-- name: MadeOfOwnPoints :one
-- Whether the point ever made or converted the product of goods from own points, so its own goods may have really
-- cost something else than their price (#1336).
SELECT EXISTS (
  SELECT 1 FROM stock_movements
  WHERE point_id = @point_id AND product_id = @product_id AND type IN ('made', 'converted_in')
    AND quantity > 0 AND made_amount IS NOT NULL
);

-- name: SupplyCancelled :one
-- Whether a supply has a cancelling movement, read after its row is locked.
SELECT EXISTS (SELECT 1 FROM stock_movements WHERE cancels_id = @id);

-- name: BatchesOf :many
-- A product's batches at a point as the audit log records them.
SELECT id, unit_price::text AS unit_price, COALESCE(internal_price::text, '')::text AS internal_price,
       quantity::text AS quantity, last_in_at, unit_vat::text AS unit_vat
FROM stock_balances
WHERE point_id = @point_id AND product_id = @product_id;

-- name: PointBalances :many
-- Each product with a batch at the point (#781): its card, what is on hand, its cost by batches and its
-- last price — the price of the batch of the latest arrival.
SELECT p.id, p.name, c.name AS category_name, p.base_unit, NOT p.is_active AS hidden,
       sum(b.quantity)::text AS on_hand, sum(b.quantity * b.unit_price)::text AS cost,
       COALESCE((SELECT l.unit_price FROM stock_balances l
                 WHERE l.point_id = @point_id AND l.product_id = p.id AND l.last_in_at > '0001-01-02'
                 ORDER BY l.last_in_at DESC, l.created_at DESC, l.id DESC LIMIT 1)::text, '')::text AS last_price
FROM stock_balances b
JOIN products p ON p.id = b.product_id
JOIN product_categories c ON c.id = p.category_id
WHERE b.point_id = @point_id
GROUP BY p.id, p.name, c.name, p.base_unit, p.is_active
ORDER BY LOWER(p.name), p.id;

-- name: BoughtBetween :one
-- What was paid for the supplies of a point dated between two days, whenever they were entered (#1308): not the
-- cancelled ones, nor what own points sent, which is another type of movement. See docs/web/stock.md#balances.
SELECT COALESCE(sum(m.amount), 0)::text AS amount
FROM stock_movements m
WHERE m.point_id = @point_id AND m.type = 'supply' AND m.occurred_on BETWEEN @from_day AND @to_day
  AND NOT EXISTS (SELECT 1 FROM stock_movements c WHERE c.cancels_id = m.id);

-- name: StockProductCard :one
-- A card of the organisation as the stock of a point shows it, hidden or not, with what is inside one
-- piece (#989).
SELECT p.id, p.name, c.name AS category_name, p.base_unit, NOT p.is_active AS hidden,
       COALESCE(p.content_quantity::text, '')::text AS content_quantity,
       COALESCE(p.content_unit, '')::text AS content_unit
FROM products p JOIN product_categories c ON c.id = p.category_id
WHERE p.org_id = @org_id AND p.id = @id;

-- name: ProductBatches :many
-- A product's batches at a point, oldest first, with since when each is there.
SELECT id, unit_price::text AS unit_price, COALESCE(internal_price::text, '')::text AS internal_price,
       quantity::text AS quantity, created_at, last_in_at, is_internal, unit_vat::text AS unit_vat,
       -- The day of the goods it was created with, whenever they were entered: the movement of the same moment.
       COALESCE((SELECT min(m.occurred_on) FROM stock_movements m WHERE m.point_id = b.point_id
                 AND m.product_id = b.product_id AND m.created_at = b.created_at), b.created_at::date)::date AS came_on
FROM stock_balances b
WHERE b.point_id = @point_id AND b.product_id = @product_id
ORDER BY created_at, id;

-- name: ProductMovements :many
-- A product's movements at a point, newest first in the order they were entered, with who made each,
-- its document, and the cancellation of a supply.
SELECT m.id, m.type, m.quantity::text AS quantity, m.amount::text AS amount, m.occurred_on, m.created_at,
       m.user_id, COALESCE(u.display_name, '')::text AS user_name, m.inventory_id, m.order_id, m.cancels_id,
       m.converts_id, c.created_at AS cancelled_at, c.user_id AS cancelled_by, COALESCE(cu.display_name, '')::text AS cancelled_by_name
FROM stock_movements m
LEFT JOIN users u ON u.id = m.user_id
LEFT JOIN stock_movements c ON c.cancels_id = m.id
LEFT JOIN users cu ON cu.id = c.user_id
WHERE m.point_id = @point_id AND m.product_id = @product_id
ORDER BY m.created_at DESC, m.id DESC;

-- name: BatchAtPoint :one
-- A batch at the point, with its product (#782).
SELECT id, product_id FROM stock_balances WHERE id = @id AND point_id = @point_id;

-- name: SetBatchPrice :exec
UPDATE stock_balances SET unit_price = @unit_price::numeric, unit_vat = @unit_vat::numeric, updated_at = @now
WHERE id = @id;

-- name: AbsorbBatch :exec
-- A batch takes another's quantity, keeping the later of the two arrivals.
UPDATE stock_balances
SET quantity = quantity + @quantity::numeric, last_in_at = GREATEST(last_in_at, @last_in), updated_at = @now
WHERE id = @id;

-- name: CountScope :many
-- The active ingredients of a count's scope — the whole stock, or one category — by name, those the
-- point never had included (#783); the active consumables too with the consumables feature (#1105).
SELECT p.id, p.name, c.name AS category_name, p.base_unit
FROM products p JOIN product_categories c ON c.id = p.category_id
WHERE p.org_id = @org_id AND (p.is_stored OR (@consumables::boolean AND p.is_consumable)) AND p.is_active
  AND (sqlc.narg(category_id)::uuid IS NULL OR p.category_id = sqlc.narg(category_id)::uuid)
ORDER BY LOWER(p.name), p.id;

-- name: LastCountInScope :one
-- The day of the last applied count at the point of any product of the scope; null when none.
SELECT max(i.counted_on)::date AS counted_on
FROM inventories i
JOIN inventory_lines l ON l.inventory_id = i.id
JOIN products p ON p.id = l.product_id
WHERE i.point_id = @point_id AND i.applied_at IS NOT NULL
  AND (sqlc.narg(category_id)::uuid IS NULL OR p.category_id = sqlc.narg(category_id)::uuid);

-- name: LastCountOfPoint :one
-- The day of the point's last applied count; null when it was never counted.
SELECT max(counted_on)::date AS counted_on FROM inventories WHERE point_id = @point_id AND applied_at IS NOT NULL;

-- name: OpenCountOfPoint :one
SELECT id FROM inventories WHERE point_id = @point_id AND applied_at IS NULL;

-- name: InsertCount :one
INSERT INTO inventories (id, point_id, category_id, counted_on, created_by, created_at, updated_at)
VALUES (gen_random_uuid(), @point_id, sqlc.narg(category_id)::uuid, @counted_on, @created_by, @now, @now)
RETURNING id;

-- name: LockCount :one
-- A count of the point with its category, locked until the transaction ends.
SELECT i.id, i.category_id, COALESCE(c.name, '')::text AS category_name, i.counted_on, i.created_by,
       COALESCE(u.display_name, '')::text AS created_by_name, i.applied_at, i.applied_by, i.created_at
FROM inventories i
LEFT JOIN product_categories c ON c.id = i.category_id
LEFT JOIN users u ON u.id = i.created_by
WHERE i.id = @id AND i.point_id = @point_id
FOR UPDATE OF i;

-- name: DeleteCountLines :exec
DELETE FROM inventory_lines WHERE inventory_id = $1;

-- name: DeleteCount :exec
DELETE FROM inventories WHERE id = $1;

-- name: CountLines :many
SELECT id, product_id, counted::text AS counted, counted_at, COALESCE(expected::text, '')::text AS expected,
       COALESCE(unit_price::text, '')::text AS unit_price
FROM inventory_lines WHERE inventory_id = $1;

-- name: UpsertCountLine :one
-- A line saved as it is entered: its quantity, when, and a unit price typed for a product with none.
INSERT INTO inventory_lines (id, inventory_id, product_id, counted, counted_at, unit_price, created_at, updated_at)
VALUES (gen_random_uuid(), @inventory_id, @product_id, @counted::numeric, @now, sqlc.narg(unit_price)::numeric,
        @now, @now)
ON CONFLICT (inventory_id, product_id)
DO UPDATE SET counted = EXCLUDED.counted, counted_at = EXCLUDED.counted_at, unit_price = EXCLUDED.unit_price,
              updated_at = EXCLUDED.updated_at
RETURNING id;

-- name: DeleteCountLine :exec
DELETE FROM inventory_lines WHERE inventory_id = @inventory_id AND product_id = @product_id;

-- name: MovementsUpTo :one
-- What a product's movements at a point add up to: entered up to a moment, for a count of the same
-- day, or dated up to a day, for an earlier one.
SELECT COALESCE(sum(quantity), 0)::text AS quantity
FROM stock_movements
WHERE point_id = @point_id AND product_id = @product_id
  AND (sqlc.narg(until)::timestamptz IS NULL OR created_at <= sqlc.narg(until)::timestamptz)
  AND (sqlc.narg(day)::date IS NULL OR occurred_on <= sqlc.narg(day)::date);

-- name: PointCounts :many
-- The counts of a point, newest first, with who started them, how many products were counted, and for
-- an applied one what its differences and openings cost.
SELECT i.id, i.category_id, COALESCE(c.name, '')::text AS category_name, i.counted_on,
       COALESCE(u.display_name, '')::text AS created_by_name, i.applied_at,
       (SELECT count(*) FROM inventory_lines l WHERE l.inventory_id = i.id)::bigint AS counted,
       COALESCE((SELECT sum(m.amount) FROM stock_movements m WHERE m.inventory_id = i.id AND m.type = 'inventory'), 0)::text
         AS difference,
       COALESCE((SELECT sum(m.amount) FROM stock_movements m WHERE m.inventory_id = i.id AND m.type = 'opening'), 0)::text
         AS opening,
       (SELECT count(*) FROM stock_movements m WHERE m.inventory_id = i.id AND m.type = 'inventory')::bigint AS differences,
       (SELECT count(*) FROM stock_movements m WHERE m.inventory_id = i.id AND m.type = 'opening')::bigint AS openings
FROM inventories i
LEFT JOIN product_categories c ON c.id = i.category_id
LEFT JOIN users u ON u.id = i.created_by
WHERE i.point_id = @point_id
ORDER BY i.counted_on DESC, i.created_at DESC;

-- name: ScopeSize :one
-- How many active ingredients a scope holds, and consumables with the consumables feature (#1105).
SELECT count(*)::bigint FROM products
WHERE org_id = @org_id AND (is_stored OR (@consumables::boolean AND is_consumable)) AND is_active
  AND (sqlc.narg(category_id)::uuid IS NULL OR category_id = sqlc.narg(category_id)::uuid);

-- name: CategoryOfOrg :one
SELECT id, name FROM product_categories WHERE org_id = @org_id AND id = @id;

-- name: StockLastBatch :one
-- The batch of the last price of a product at a point, with its internal price: a count's surplus comes
-- into it (#784). Whether it holds goods from an own point, what they really cost (#1313) and the VAT in both (#1320).
SELECT unit_price::text AS unit_price, COALESCE(internal_price::text, '')::text AS internal_price, is_internal,
       COALESCE(made_price::text, '')::text AS made_price, unit_vat::text AS unit_vat, made_vat::text AS made_vat
FROM stock_balances
WHERE point_id = @point_id AND product_id = @product_id AND last_in_at > '0001-01-02'
ORDER BY last_in_at DESC, created_at DESC, id DESC
LIMIT 1;

-- name: SetCountLineExpected :exec
-- What should have been there, kept on a line when its count is applied.
UPDATE inventory_lines SET expected = @expected::numeric, updated_at = @now WHERE id = @id;

-- name: MarkCountApplied :exec
UPDATE inventories SET applied_by = @applied_by, applied_at = @now, updated_at = @now WHERE id = @id;

-- name: CountMovements :many
-- What an applied count wrote, by product and type: the cost of its differences and openings.
SELECT product_id, type, sum(amount)::text AS amount
FROM stock_movements
WHERE inventory_id = $1
GROUP BY product_id, type;

-- name: MonthIngredients :many
-- What left the stock of each point of an organisation for good between two days (#821): count shortages less
-- surpluses, the goods of completed orders delivered to guests on the day they were completed, less what refunds
-- returned on their own day. Not openings, what orders made, or what shipments moved to other points. By movement
-- amounts, which carry the sign of the quantity: what left is the negated sum. With the consumables feature a
-- consumable card is left out — its count differences, the only movements of these types it has, stand in
-- MonthConsumables (#1145). from_points is the part of it taken from batches of goods from own points (#1151).
SELECT m.point_id, (-sum(m.amount))::text AS ingredients, (-sum(m.internal_amount))::text AS from_points
FROM stock_movements m
JOIN points p ON p.id = m.point_id
JOIN products pr ON pr.id = m.product_id
WHERE p.org_id = @org_id AND m.type IN ('inventory', 'sale', 'refund')
  AND NOT (@consumables::boolean AND pr.is_consumable)
  AND m.occurred_on BETWEEN @from_day AND @to_day
  -- What a refund of an order to another point brings back never left as ingredients (#822).
  AND (m.type <> 'refund'
       OR NOT EXISTS (SELECT 1 FROM orders o WHERE o.id = m.order_id AND o.customer = 'point'))
GROUP BY m.point_id;

-- name: LastCountsOn :many
-- The day of each point's last applied count on or before a day (#821).
SELECT i.point_id, max(i.counted_on)::date AS counted_on
FROM inventories i
JOIN points p ON p.id = i.point_id
WHERE p.org_id = @org_id AND i.applied_at IS NOT NULL AND i.counted_on <= @to_day
GROUP BY i.point_id;

-- name: TakenAtNoPrice :many
-- The products taken out of a point's stock at no price between two days (#821): a deduction at no cost before the
-- product's first priced arrival at the point, from the batch created at zero, which makes the month look cheaper
-- than it was. By point, then name.
SELECT DISTINCT m.point_id, m.product_id, pr.name
FROM stock_movements m
JOIN points p ON p.id = m.point_id
JOIN products pr ON pr.id = m.product_id
WHERE p.org_id = @org_id AND m.quantity < 0 AND m.amount = 0
  AND m.occurred_on BETWEEN @from_day AND @to_day
  AND NOT EXISTS (SELECT 1 FROM stock_movements e
                  WHERE e.point_id = m.point_id AND e.product_id = m.product_id AND e.quantity > 0 AND e.amount > 0
                    AND e.created_at < m.created_at)
ORDER BY m.point_id, pr.name, m.product_id;

-- name: MonthEarned :many
-- What each point of an organisation earned between two days by its orders to ship (#822), by customer: the totals
-- of those completed on those days — a point's at internal prices, a guest's with the delivery price — less the
-- refund rows dated on those days and the delivery prices given back on them; and, of the orders to other points,
-- what their goods cost: their transfer_out less what refunds brought back into stock, on those days.
WITH d AS (
    SELECT o.point_id, o.customer, o.total AS amount, 0::numeric AS cost
    FROM orders o
    WHERE o.type = 'shipment' AND o.status = 'completed' AND o.completed_on BETWEEN @from_day AND @to_day
    UNION ALL
    SELECT o.point_id, o.customer, -l.total, 0
    FROM order_lines l
    JOIN orders o ON o.id = l.order_id
    WHERE o.type = 'shipment' AND l.is_refund AND l.total IS NOT NULL
      AND l.refunded_on BETWEEN @from_day AND @to_day
    UNION ALL
    SELECT o.point_id, o.customer, -o.delivery_price, 0
    FROM orders o
    WHERE o.type = 'shipment' AND o.delivery_refunded_on BETWEEN @from_day AND @to_day
      AND o.delivery_price IS NOT NULL
    UNION ALL
    SELECT o.point_id, o.customer, 0, -m.amount
    FROM stock_movements m
    JOIN orders o ON o.id = m.order_id
    WHERE o.type = 'shipment' AND o.customer = 'point' AND m.type IN ('transfer_out', 'refund')
      AND m.occurred_on BETWEEN @from_day AND @to_day
)
SELECT d.point_id, d.customer, COALESCE(sum(d.amount), 0)::text AS amount, COALESCE(sum(d.cost), 0)::text AS cost
FROM d
JOIN points p ON p.id = d.point_id
WHERE p.org_id = @org_id
GROUP BY d.point_id, d.customer;

-- name: MonthSales :many
-- What each point of an organisation sold to guests between two days, with the sales feature (#1150): its guests'
-- orders — on site, to go and delivered, with the delivery price — on the day they were paid, less the refund rows
-- dated on those days and the delivery prices given back on them. Of them, sold without a recipe: the lines of
-- completed orders paid on those days that took neither goods nor ingredients — nothing from stock, and a product
-- with no recipe — at what was paid, less the refund rows of such lines dated on those days. See
-- docs/operations/economics/costs.md#ingredients-in-the-month-report.
WITH bare AS (
    SELECT l.id
    FROM order_lines l
    JOIN orders o ON o.id = l.order_id
    WHERE o.customer = 'guest' AND NOT l.is_refund AND COALESCE(l.from_stock, 0) = 0
      AND NOT EXISTS (SELECT 1 FROM recipe_lines r WHERE r.product_id = l.product_id)
), d AS (
    SELECT o.point_id, o.total AS sales, 0::numeric AS bare
    FROM orders o
    WHERE o.customer = 'guest' AND o.status <> 'cancelled' AND o.total IS NOT NULL
      AND o.paid_on BETWEEN @from_day AND @to_day
    UNION ALL
    SELECT o.point_id, 0, l.total
    FROM order_lines l
    JOIN orders o ON o.id = l.order_id
    WHERE o.customer = 'guest' AND o.status = 'completed' AND o.paid_on BETWEEN @from_day AND @to_day
      AND l.total IS NOT NULL AND l.id IN (SELECT id FROM bare)
    UNION ALL
    SELECT o.point_id, -l.total, CASE WHEN l.original_line_id IN (SELECT id FROM bare) THEN -l.total ELSE 0 END
    FROM order_lines l
    JOIN orders o ON o.id = l.order_id
    WHERE o.customer = 'guest' AND l.is_refund AND l.total IS NOT NULL
      AND l.refunded_on BETWEEN @from_day AND @to_day
    UNION ALL
    SELECT o.point_id, -o.delivery_price, 0
    FROM orders o
    WHERE o.customer = 'guest' AND o.delivery_price IS NOT NULL
      AND o.delivery_refunded_on BETWEEN @from_day AND @to_day
)
SELECT d.point_id, COALESCE(sum(d.sales), 0)::text AS sales, COALESCE(sum(d.bare), 0)::text AS bare
FROM d
JOIN points p ON p.id = d.point_id
WHERE p.org_id = @org_id
GROUP BY d.point_id;

-- name: MonthGoods :many
-- What left the stock of each point of an organisation for good between two days, with the month_economics feature
-- (#1313): what guests' orders took, what was sent to other points on the day the order was completed, count shortages
-- less surpluses, less what refunds brought back. ingredients is what the point bought or made, from_points what other
-- points sent it, at internal prices. org_cost is the same for the organisation: goods from own points at what they
-- really cost where it is known, and nothing of what only moved between its points. Consumables stand in
-- MonthConsumables. See docs/operations/economics/point-economics.md#two-blocks-with-the-same-lines.
SELECT m.point_id, (-sum(m.amount - m.internal_amount))::text AS ingredients,
       (-sum(m.internal_amount))::text AS from_points,
       (-sum(CASE WHEN m.type = 'transfer_out' OR o.customer = 'point' THEN 0 ELSE COALESCE(m.made_amount, m.amount) END))::text AS org_cost
FROM stock_movements m
JOIN points p ON p.id = m.point_id
JOIN products pr ON pr.id = m.product_id
LEFT JOIN orders o ON o.id = m.order_id
WHERE p.org_id = @org_id AND m.type IN ('inventory', 'sale', 'refund', 'transfer_out') AND NOT pr.is_consumable
  AND m.occurred_on BETWEEN @from_day AND @to_day
GROUP BY m.point_id;

-- name: MonthLostOnTheWay :one
-- What an organisation lost of the goods sent between its points, between two days (#1313): the refund rows of orders
-- to other points whose goods did not come back, at what they really cost where it is known. They left the stock for
-- good and reached no other.
SELECT COALESCE(sum(l.quantity * COALESCE(t.made_amount, t.amount) / t.quantity), 0)::text AS amount
FROM order_lines l
JOIN orders o ON o.id = l.order_id
JOIN points p ON p.id = o.point_id
JOIN stock_movements t ON t.order_id = o.id AND t.product_id = l.product_id AND t.type = 'transfer_out'
WHERE p.org_id = @org_id AND o.type = 'shipment' AND o.customer = 'point' AND l.is_refund
  AND l.returned_to_stock IS NOT TRUE AND l.refunded_on BETWEEN @from_day AND @to_day;

-- name: MonthOnePriceProfit :one
-- The profit on shipments of the goods own points received with one price, on the days their orders were completed
-- (#1313): the organisation counts such goods the former way, less this profit. Goods received with both prices need
-- none of it.
SELECT COALESCE(sum(i.amount - i.quantity * COALESCE(t.made_amount, t.amount) / t.quantity), 0)::text AS amount
FROM stock_movements i
JOIN shipments s ON s.id = i.shipment_id
JOIN orders o ON o.id = s.order_id
JOIN points p ON p.id = o.point_id
JOIN stock_movements t ON t.order_id = o.id AND t.product_id = i.product_id AND t.type = 'transfer_out'
WHERE p.org_id = @org_id AND i.type = 'transfer_in' AND i.made_amount IS NULL
  AND o.completed_on BETWEEN @from_day AND @to_day;

-- name: MonthRevenue :many
-- What each point of an organisation sold to guests between two days, with the month_economics feature (#1313): the
-- orders paid on those days at the prices before discounts, deliveries with their price; what discounts took off them;
-- and what was given back on those days, whenever the order was paid. The three make what guests paid. See
-- docs/operations/discounts/bearers.md.
WITH d AS (
    SELECT o.point_id, o.total + COALESCE(x.off, 0) AS full_price, COALESCE(x.off, 0) AS discounts,
           0::numeric AS refunds
    FROM orders o
    LEFT JOIN (SELECT l.order_id, sum(l.discount_amount) AS off
               FROM order_lines l WHERE NOT l.is_refund GROUP BY l.order_id) x ON x.order_id = o.id
    WHERE o.customer = 'guest' AND o.status <> 'cancelled' AND o.total IS NOT NULL
      AND o.paid_on BETWEEN @from_day AND @to_day
    UNION ALL
    SELECT o.point_id, 0, 0, l.total
    FROM order_lines l
    JOIN orders o ON o.id = l.order_id
    WHERE o.customer = 'guest' AND l.is_refund AND l.total IS NOT NULL
      AND l.refunded_on BETWEEN @from_day AND @to_day
    UNION ALL
    SELECT o.point_id, 0, 0, o.delivery_price
    FROM orders o
    WHERE o.customer = 'guest' AND o.delivery_price IS NOT NULL
      AND o.delivery_refunded_on BETWEEN @from_day AND @to_day
)
SELECT d.point_id, COALESCE(sum(d.full_price), 0)::text AS full_price, COALESCE(sum(d.discounts), 0)::text AS discounts,
       COALESCE(sum(d.refunds), 0)::text AS refunds
FROM d
JOIN points p ON p.id = d.point_id
WHERE p.org_id = @org_id
GROUP BY d.point_id;

-- name: MonthDiscounts :many
-- What each discount took off at each point of an organisation between two days, with the month_economics feature
-- (#1314): of the same orders as MonthRevenue, so the sums meet, by the name the discount had in the order. An order
-- counts once for a discount on however many of its lines it stands; pieces are the quantity of those lines. Refund
-- lines change none of it. See docs/operations/discounts/bearers.md.
SELECT o.point_id, COALESCE(l.discount_name, '')::text AS name, count(DISTINCT o.id)::bigint AS orders,
       sum(l.quantity)::text AS pieces, sum(l.discount_amount)::text AS amount
FROM order_lines l
JOIN orders o ON o.id = l.order_id
JOIN points p ON p.id = o.point_id
WHERE p.org_id = @org_id AND o.customer = 'guest' AND o.status <> 'cancelled' AND o.total IS NOT NULL
  AND o.paid_on BETWEEN @from_day AND @to_day
  AND NOT l.is_refund AND l.discount_amount IS NOT NULL
GROUP BY o.point_id, COALESCE(l.discount_name, '');

-- name: LockConversion :one
-- A conversion at the point (#997): its converted_out, locked until the transaction ends, with the
-- converted_in joined to it and the cancellation of the converted_out if any; the part of its amount from goods of
-- own points (#1149), and what it really cost, empty when not known (#1313); the same of the converted_in (#1336); and
-- the VAT in each (#1320).
SELECT o.id, o.product_id AS from_product_id, (-o.quantity)::text AS from_quantity, (-o.amount)::text AS amount,
       (-o.internal_amount)::text AS internal_amount, COALESCE((-o.made_amount)::text, '')::text AS made_amount,
       (-o.vat_amount)::text AS vat_amount, (-o.made_vat_amount)::text AS made_vat_amount,
       i.vat_amount::text AS to_vat_amount, i.made_vat_amount::text AS to_made_vat_amount,
       o.occurred_on, o.created_at, o.user_id, i.id AS in_id, i.product_id AS to_product_id,
       i.quantity::text AS to_quantity, COALESCE(i.made_amount::text, '')::text AS to_made_amount,
       c.created_at AS cancelled_at, c.user_id AS cancelled_by
FROM stock_movements o
JOIN stock_movements i ON i.converts_id = o.id
LEFT JOIN stock_movements c ON c.cancels_id = o.id
WHERE o.id = @id AND o.point_id = @point_id AND o.type = 'converted_out'
FOR UPDATE OF o;

-- name: ConversionAt :one
-- A conversion at the point as its movements read it (#998), not locked: its converted_out, the converted_in
-- joined to it and the cancellation of the converted_out if any.
SELECT o.id, o.product_id AS from_product_id, (-o.quantity)::text AS from_quantity, (-o.amount)::text AS amount,
       o.occurred_on, o.created_at, o.user_id, i.id AS in_id, i.product_id AS to_product_id,
       i.quantity::text AS to_quantity, c.created_at AS cancelled_at, c.user_id AS cancelled_by
FROM stock_movements o
JOIN stock_movements i ON i.converts_id = o.id
LEFT JOIN stock_movements c ON c.cancels_id = o.id
WHERE o.id = @id AND o.point_id = @point_id AND o.type = 'converted_out';

-- name: ConsumablesOfProducts :many
-- What goes with each of the products for a type of order (#1107): the consumable and the quantity, in its
-- base unit. See docs/operations/catalog/consumables.md#what-goes-with-a-product-is-said-on-its-card.
SELECT pc.product_id, pc.consumable_id, pc.quantity::text AS quantity
FROM product_consumables pc
WHERE pc.product_id = ANY(@ids::uuid[]) AND pc.order_type = @order_type;

-- name: MonthConsumables :many
-- The consumables each point of an organisation used between two days (#1145): what orders took, less what
-- cancelling them brought back, and count shortages less surpluses of consumable cards, at cost, on their days.
-- See docs/operations/economics/costs.md#ingredients-in-the-month-report.
SELECT m.point_id, (-sum(m.amount))::text AS consumables
FROM stock_movements m
JOIN points p ON p.id = m.point_id
JOIN products pr ON pr.id = m.product_id
WHERE p.org_id = @org_id AND pr.is_consumable AND m.type IN ('consumable', 'inventory')
  AND m.occurred_on BETWEEN @from_day AND @to_day
GROUP BY m.point_id;
