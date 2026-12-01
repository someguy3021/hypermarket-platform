-- +goose Up
CREATE TABLE products (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    sku         text NOT NULL UNIQUE,
    title       text NOT NULL,
    description text NOT NULL DEFAULT '',
    brand       text NOT NULL DEFAULT '',
    category    text NOT NULL,
    price_minor bigint NOT NULL CHECK (price_minor >= 0),
    currency    char(3) NOT NULL DEFAULT 'RUB',
    image_url   text NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

-- Keyset pagination walks (created_at, id) from the tail; both indexes
-- serve List with and without the category filter.
CREATE INDEX products_keyset_idx ON products (created_at DESC, id DESC);
CREATE INDEX products_category_keyset_idx ON products (category, created_at DESC, id DESC);

-- +goose Down
DROP TABLE IF EXISTS products;
