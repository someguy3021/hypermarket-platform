-- +goose Down
DELETE FROM products WHERE sku LIKE 'HM-%';
