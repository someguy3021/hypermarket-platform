-- +goose Up
CREATE TABLE reviews (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    sku        text NOT NULL,
    author     text NOT NULL,
    rating     integer NOT NULL CHECK (rating BETWEEN 1 AND 5),
    text       text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX reviews_sku_keyset_idx ON reviews (sku, created_at DESC, id DESC);

-- Incremental aggregate: running sum + count per SKU.
CREATE TABLE product_ratings (
    sku        text PRIMARY KEY,
    sum        bigint NOT NULL CHECK (sum >= 0),
    count      bigint NOT NULL CHECK (count >= 0)
);

-- +goose Down
DROP TABLE product_ratings;
DROP TABLE reviews;
