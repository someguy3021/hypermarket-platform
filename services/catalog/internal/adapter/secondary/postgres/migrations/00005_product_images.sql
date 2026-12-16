-- +goose Up
-- Placeholder product imagery: category-styled SVG artwork served by the
-- storefront from /products/<sku>.svg (generated in storefront/public).
-- image_url stays a plain path; next/image may proxy it later.
UPDATE products
SET image_url = '/products/' || sku || '.svg'
WHERE image_url IS NULL OR image_url = '';

-- +goose Down
UPDATE products
SET image_url = ''
WHERE image_url LIKE '/products/%';
