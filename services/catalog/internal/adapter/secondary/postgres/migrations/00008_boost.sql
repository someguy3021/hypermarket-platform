-- +goose Up
-- Paid promotion (S7): boosted cards lead the storefront home feed while
-- the horizon is live. The demo backfill promotes one card for a week so
-- the effect is visible immediately.
ALTER TABLE products ADD COLUMN boost_until timestamptz;

UPDATE products
   SET boost_until = now() + INTERVAL '7 days'
 WHERE sku = 'HM-CPU-001';

-- +goose Down
ALTER TABLE products DROP COLUMN IF EXISTS boost_until;
