-- name: OrgTaxes :many
-- Every tax of the organisation, the latest month first (#1315).
SELECT id, starts_on, base, rate::text AS rate FROM org_taxes WHERE org_id = $1 ORDER BY starts_on DESC;

-- name: OrgTaxFrom :one
-- The tax from that month, if any, locked until the transaction ends.
SELECT id, base, rate::text AS rate FROM org_taxes WHERE org_id = $1 AND starts_on = $2 FOR UPDATE;

-- name: OrgTaxInForce :one
-- The tax in force on the day: the one with the latest month not after it.
SELECT base, rate::text AS rate FROM org_taxes
WHERE org_id = @org_id AND starts_on <= @day
ORDER BY starts_on DESC
LIMIT 1;

-- name: InsertOrgTax :one
INSERT INTO org_taxes (id, org_id, starts_on, base, rate, created_at, updated_at)
VALUES (gen_random_uuid(), @org_id, @starts_on, @base, @rate::numeric, @now, @now)
RETURNING id;

-- name: ReplaceOrgTax :exec
-- A second change for the same month replaces the first and keeps its row.
UPDATE org_taxes SET base = @base, rate = @rate::numeric, updated_at = @now WHERE id = @id;

-- name: DeleteOrgTax :exec
DELETE FROM org_taxes WHERE id = $1;

-- name: OrgCardFees :many
-- Every card fee of the organisation, the latest month first (#1315).
SELECT id, starts_on, rate::text AS rate FROM org_card_fees WHERE org_id = $1 ORDER BY starts_on DESC;

-- name: OrgCardFeeFrom :one
-- The card fee from that month, if any, locked until the transaction ends.
SELECT id, rate::text AS rate FROM org_card_fees WHERE org_id = $1 AND starts_on = $2 FOR UPDATE;

-- name: OrgCardFeeInForce :one
-- The card fee in force on the day: the one with the latest month not after it.
SELECT rate::text AS rate FROM org_card_fees
WHERE org_id = @org_id AND starts_on <= @day
ORDER BY starts_on DESC
LIMIT 1;

-- name: InsertOrgCardFee :one
INSERT INTO org_card_fees (id, org_id, starts_on, rate, created_at, updated_at)
VALUES (gen_random_uuid(), @org_id, @starts_on, @rate::numeric, @now, @now)
RETURNING id;

-- name: ReplaceOrgCardFee :exec
-- A second change for the same month replaces the first and keeps its row.
UPDATE org_card_fees SET rate = @rate::numeric, updated_at = @now WHERE id = @id;

-- name: DeleteOrgCardFee :exec
DELETE FROM org_card_fees WHERE id = $1;

-- name: MonthPaidByCard :many
-- What guests paid by card at each point of an organisation between two days, deliveries with their price: what the
-- card fee is counted from. A refund does not lower it, since the bank keeps the fee of what was paid. See
-- docs/operations/economics/point-economics.md#the-card-fee.
SELECT t.point_id, sum(t.amount)::text AS paid
FROM order_transactions t
JOIN orders o ON o.id = t.order_id
JOIN points p ON p.id = t.point_id
WHERE p.org_id = @org_id AND t.type = 'payment' AND t.method = 'card' AND o.status <> 'cancelled'
  AND t.occurred_on BETWEEN @from_day AND @to_day
GROUP BY t.point_id;

-- name: OrgVats :many
-- Every change of the organisation's VAT, the latest month first (#1319).
SELECT id, starts_on, pays, rate::text AS rate FROM org_vat WHERE org_id = $1 ORDER BY starts_on DESC;

-- name: OrgVatFrom :one
-- The change of VAT from that month, if any, locked until the transaction ends.
SELECT id, pays, rate::text AS rate FROM org_vat WHERE org_id = $1 AND starts_on = $2 FOR UPDATE;

-- name: OrgPaysVat :one
-- Whether the organisation pays VAT on the day: the change with the latest month not after it.
SELECT pays FROM org_vat
WHERE org_id = @org_id AND starts_on <= @day
ORDER BY starts_on DESC
LIMIT 1;

-- name: InsertOrgVat :one
INSERT INTO org_vat (id, org_id, starts_on, pays, rate, created_at, updated_at)
VALUES (gen_random_uuid(), @org_id, @starts_on, @pays, @rate::numeric, @now, @now)
RETURNING id;

-- name: ReplaceOrgVat :exec
-- A second change for the same month replaces the first and keeps its row.
UPDATE org_vat SET pays = @pays, rate = @rate::numeric, updated_at = @now WHERE id = @id;

-- name: DeleteOrgVat :exec
DELETE FROM org_vat WHERE id = $1;
