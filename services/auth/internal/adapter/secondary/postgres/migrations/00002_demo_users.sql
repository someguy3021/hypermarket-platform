-- +goose Up
-- Demo accounts for reviewers (grand-plan polish): the storefront login
-- needs ready-made buyer AND admin logins — registration always creates a
-- buyer, so the admin role is unreachable without a seed. The hash is
-- bcrypt("password123").
INSERT INTO users (username, password_hash, role)
VALUES
    ('demo', '$2a$10$m5cgocvAKRoDSLJX6xSneeFROZSdq5cPiaqs9NOw4p9dvdMP8WTw.', 'buyer'),
    ('admin', '$2a$10$m5cgocvAKRoDSLJX6xSneeFROZSdq5cPiaqs9NOw4p9dvdMP8WTw.', 'admin')
ON CONFLICT (username) DO NOTHING;

-- +goose Down
DELETE FROM users WHERE username IN ('demo', 'admin') AND password_hash = '$2a$10$m5cgocvAKRoDSLJX6xSneeFROZSdq5cPiaqs9NOw4p9dvdMP8WTw.';
