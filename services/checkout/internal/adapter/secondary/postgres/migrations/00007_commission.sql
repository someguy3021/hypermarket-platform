-- +goose Up
-- Platform commission snapshot (S6): the fee is frozen per line at order
-- time, so tariff changes never rewrite financial history. Demo tariff:
-- a flat 15% of the paid line revenue; the backfill mirrors it onto the
-- existing lines (the fee follows the campaign-discounted line price).
ALTER TABLE order_items ADD COLUMN commission_percent double precision NOT NULL DEFAULT 15.0;
ALTER TABLE order_items ADD COLUMN platform_fee_minor bigint NOT NULL DEFAULT 0;

UPDATE order_items
   SET platform_fee_minor = ROUND(
         (unit_price_minor * quantity * (100 - discount_percent) / 100.0)
         * commission_percent / 100.0)::bigint
 WHERE platform_fee_minor = 0;

-- +goose Down
ALTER TABLE order_items DROP COLUMN IF EXISTS platform_fee_minor;
ALTER TABLE order_items DROP COLUMN IF EXISTS commission_percent;
