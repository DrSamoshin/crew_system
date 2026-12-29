-- Conversion movements (#993, story #986): one ingredient at a point becomes another, written as a pair
-- converted_out / converted_in joined by converts_id on the converted_in. Expand only: one nullable
-- column, null on every existing row, and two more types on the type CHECK; existing rows are untouched,
-- and nothing writes them while conversion is off. Down restores the CHECK as 00026_order_shipment.sql
-- left it and drops converts_id; once a conversion movement exists the restored CHECK refuses it and
-- Down fails without losing anything. See docs/operations/stock/stock-movements.md and conversion.md.

-- +goose Up
ALTER TABLE stock_movements
    -- On converted_in: the converted_out it came from, of the same point and day (checked by the API).
    ADD COLUMN converts_id UUID UNIQUE REFERENCES stock_movements (id),
    DROP CONSTRAINT stock_movements_type_check,
    ADD CONSTRAINT stock_movements_type_check
        CHECK (type IN ('supply', 'supply_cancelled', 'inventory', 'opening', 'made', 'used',
                        'transfer_in', 'transfer_out', 'sale', 'refund', 'converted_out', 'converted_in'));

-- +goose Down
ALTER TABLE stock_movements
    DROP CONSTRAINT stock_movements_type_check,
    ADD CONSTRAINT stock_movements_type_check
        CHECK (type IN ('supply', 'supply_cancelled', 'inventory', 'opening', 'made', 'used',
                        'transfer_in', 'transfer_out', 'sale', 'refund'));

ALTER TABLE stock_movements
    DROP COLUMN converts_id;
