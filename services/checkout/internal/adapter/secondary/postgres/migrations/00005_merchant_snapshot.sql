-- +goose Up
-- Seller platform S1: order_items snapshot the merchant of every line so
-- seller analytics/finance never depend on the live catalog.
ALTER TABLE order_items ADD COLUMN merchant_id text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE order_items DROP COLUMN IF EXISTS merchant_id;
