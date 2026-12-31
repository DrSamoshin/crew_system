-- The VAT of sales (#1321, story #1318), expand: the rate of a product's sales and the rate an order's line was sold with.
-- Two nullable columns, null on every existing row: a product follows the organisation's rate, and no VAT was paid on what
-- was sold. The running version neither reads nor writes them, and no data is migrated. Nothing writes them while the vat
-- flag is off, so Down, which drops both, loses no data until then. See docs/operations/economics/point-economics.md#vat.

-- +goose Up
-- The VAT within the price it is sold at, a percentage; 0 is no VAT, NULL while it follows the organisation's rate.
ALTER TABLE products ADD COLUMN vat_rate NUMERIC(5, 2) CHECK (vat_rate >= 0 AND vat_rate <= 100);
-- The rate of a guest's line when it was sold, copied by its refunds; NULL when no VAT was paid.
ALTER TABLE order_lines ADD COLUMN vat_rate NUMERIC(5, 2) CHECK (vat_rate >= 0 AND vat_rate <= 100);

-- +goose Down
ALTER TABLE order_lines DROP COLUMN vat_rate;
ALTER TABLE products DROP COLUMN vat_rate;
