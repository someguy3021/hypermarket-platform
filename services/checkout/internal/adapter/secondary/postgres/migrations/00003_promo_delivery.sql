-- +goose Up
-- Checkout page (grand-plan phase C): delivery choices, promo codes.
ALTER TABLE orders ADD COLUMN delivery_method text NOT NULL DEFAULT 'courier';
ALTER TABLE orders ADD COLUMN address text NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN promo_code text NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN discount_minor bigint NOT NULL DEFAULT 0;

CREATE TABLE promo_codes (
    code             text PRIMARY KEY,
    discount_percent integer NOT NULL CHECK (discount_percent BETWEEN 1 AND 90),
    active           boolean NOT NULL DEFAULT true
);

INSERT INTO promo_codes (code, discount_percent, active)
VALUES ('OZON10', 10, true), ('WELCOME5', 5, true);

-- +goose Down
DROP TABLE IF EXISTS promo_codes;
ALTER TABLE orders DROP COLUMN IF EXISTS discount_minor;
ALTER TABLE orders DROP COLUMN IF EXISTS promo_code;
ALTER TABLE orders DROP COLUMN IF EXISTS address;
ALTER TABLE orders DROP COLUMN IF EXISTS delivery_method;
