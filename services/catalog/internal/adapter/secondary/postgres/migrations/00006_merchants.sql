-- +goose Up
-- Merchant platform (seller grand plan S1): merchants own products.
-- The official "Hypermarket" store adopts every existing product so the
-- storefront keeps working unchanged; new products may belong to any
-- registered seller.
CREATE TABLE merchants (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug        text NOT NULL UNIQUE,
    title       text NOT NULL,
    logo_url    text NOT NULL DEFAULT '',
    description text NOT NULL DEFAULT '',
    status      text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
    created_at  timestamptz NOT NULL DEFAULT now()
);

INSERT INTO merchants (id, slug, title, description)
VALUES ('00000000-0000-0000-0000-00000000e001', 'hypermarket', 'Hypermarket', 'Официальный магазин проекта');

ALTER TABLE products ADD COLUMN merchant_id uuid REFERENCES merchants (id);

-- Adopt existing catalog into the official store.
UPDATE products SET merchant_id = '00000000-0000-0000-0000-00000000e001'
WHERE merchant_id IS NULL;

-- +goose Down
ALTER TABLE products DROP COLUMN IF EXISTS merchant_id;
DELETE FROM merchants WHERE slug = 'hypermarket';
DROP TABLE IF EXISTS merchants;
