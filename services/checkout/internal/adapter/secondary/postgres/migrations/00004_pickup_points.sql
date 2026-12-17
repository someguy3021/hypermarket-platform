-- +goose Up
-- Pickup-point network (grand-plan phase D): the checkout picker and ETA
-- compute over this table.
CREATE TABLE pickup_points (
    id      text PRIMARY KEY,
    title   text NOT NULL,
    city    text NOT NULL,
    address text NOT NULL,
    active  boolean NOT NULL DEFAULT true
);

INSERT INTO pickup_points (id, title, city, address, active) VALUES
('pvz-001', 'ПВЗ №1 — ТЦ «Речной»', 'Москва', 'Речной вокзал, 5', true),
('pvz-002', 'ПВЗ №2 — Кузнецкий', 'Москва', 'Кузнецкий Мост, 12', true),
('pvz-003', 'ПВЗ №3 — Невский', 'Санкт-Петербург', 'Невский проспект, 88', true),
('pvz-004', 'ПВЗ №4 — Пионерская', 'Санкт-Петербург', 'Пионерская, 3', true),
('pvz-005', 'ПВЗ №5 — Центральный', 'Екатеринбург', 'Ленина, 40', true),
('pvz-006', 'ПВЗ №6 — Красноколлегия', 'Новосибирск', 'Красный проспект, 17', true),
('pvz-007', 'ПВЗ №7 — ТЦ «Максим»', 'Казань', 'Пушкина, 9', true),
('pvz-008', 'ПВЗ №8 — Закрытый сезон', 'Москва', 'Тестовая, 1', false);

-- +goose Down
DROP TABLE IF EXISTS pickup_points;
