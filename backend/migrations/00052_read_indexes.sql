-- Indexes for the way orders, stock movements, the audit log and shift assignments are read (#1393):
-- PostgreSQL makes none for a foreign key, so one order's lines or one product's movements were found by
-- reading the whole table. Other foreign keys, such as those to users, stay without one on purpose.
-- Expand only: nothing but indexes is added, no data or answer changes, and the running version is
-- unaffected. Each build locks writes to its table until the migration ends. Down drops the indexes and
-- loses nothing. See docs/operations/schema.md.

-- +goose Up
-- The orders completed on a day.
CREATE INDEX orders_completed_idx ON orders (point_id, completed_on);
-- The orders in progress and what they reserve.
CREATE INDEX orders_in_progress_idx ON orders (point_id) WHERE status IN ('open', 'assembled');

CREATE INDEX order_lines_order_idx ON order_lines (order_id);
-- Read by the foreign key itself, for each line deleted.
CREATE INDEX order_lines_original_line_idx ON order_lines (original_line_id) WHERE original_line_id IS NOT NULL;

-- A product's movements at a point and its latest arrival.
CREATE INDEX stock_movements_product_idx ON stock_movements (point_id, product_id, created_at);
-- The movements of a month.
CREATE INDEX stock_movements_day_idx ON stock_movements (point_id, occurred_on);
CREATE INDEX stock_movements_order_idx ON stock_movements (order_id) WHERE order_id IS NOT NULL;
CREATE INDEX stock_movements_inventory_idx ON stock_movements (inventory_id) WHERE inventory_id IS NOT NULL;
CREATE INDEX stock_movements_shipment_idx ON stock_movements (shipment_id) WHERE shipment_id IS NOT NULL;

-- Who made a refund.
CREATE INDEX audit_records_target_idx ON audit_records (target_id);
-- The log of an organisation, newest first.
CREATE INDEX audit_records_org_idx ON audit_records (org_id, occurred_at DESC);

CREATE INDEX shift_assignments_shift_idx ON shift_assignments (shift_id);

-- +goose Down
DROP INDEX shift_assignments_shift_idx;
DROP INDEX audit_records_org_idx;
DROP INDEX audit_records_target_idx;
DROP INDEX stock_movements_shipment_idx;
DROP INDEX stock_movements_inventory_idx;
DROP INDEX stock_movements_order_idx;
DROP INDEX stock_movements_day_idx;
DROP INDEX stock_movements_product_idx;
DROP INDEX order_lines_original_line_idx;
DROP INDEX order_lines_order_idx;
DROP INDEX orders_in_progress_idx;
DROP INDEX orders_completed_idx;
