-- +goose Up
-- Seller platform S1: demo seller account (bcrypt of "password123" — same
-- as demo/admin). The storefront register flow also creates sellers.
INSERT INTO users (username, password_hash, role)
VALUES ('seller', '$2a$10$m5cgocvAKRoDSLJX6xSneeFROZSdq5cPiaqs9NOw4p9dvdMP8WTw.', 'seller')
ON CONFLICT (username) DO NOTHING;

-- +goose Down
DELETE FROM users WHERE username = 'seller' AND role = 'seller';
