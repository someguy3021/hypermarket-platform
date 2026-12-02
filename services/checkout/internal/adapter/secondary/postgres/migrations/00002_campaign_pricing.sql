-- +goose Up
-- Campaign pricing snapshots (blueprint §3 campaigns are live: checkout
-- stores the effective price and which campaign produced it).
ALTER TABLE order_items
    ADD COLUMN discount_percent integer NOT NULL DEFAULT 0 CHECK (discount_percent BETWEEN 0 AND 99),
    ADD COLUMN campaign_id text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE order_items
    DROP COLUMN discount_percent,
    DROP COLUMN campaign_id;
