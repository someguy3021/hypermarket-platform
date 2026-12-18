-- +goose Up
-- Seller replies on reviews (phase S5): one reply per review, authored by
-- the merchant.
ALTER TABLE reviews ADD COLUMN reply_text text NOT NULL DEFAULT '';
ALTER TABLE reviews ADD COLUMN replied_at timestamptz;

-- +goose Down
ALTER TABLE reviews DROP COLUMN IF EXISTS replied_at;
ALTER TABLE reviews DROP COLUMN IF EXISTS reply_text;
