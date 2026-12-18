-- +goose Up
-- FBS-lite shipping lifecycle on merchant order lines (seller plan S4).
ALTER TABLE order_items ADD COLUMN shipping_status text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE order_items DROP COLUMN IF EXISTS shipping_status;
