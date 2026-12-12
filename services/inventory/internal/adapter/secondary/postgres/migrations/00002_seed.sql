-- +goose Up
-- Demo stock levels matching the catalog seed SKUs.
-- HM-SP-004 carries a single unit on purpose: the oversell race demo.
-- reserved starts at 0: stock.reserved is NOT NULL without a default, so
-- the column must be set explicitly on a fresh database (fixed after the
-- full-profile live run tripped it, 2026-12-11).
INSERT INTO stock (sku, available, reserved)
SELECT sku, available, 0 FROM (VALUES
  ('HM-SP-001', 150), ('HM-SP-002', 200), ('HM-SP-003', 40),
  ('HM-SP-004', 1),   ('HM-SP-005', 120), ('HM-SP-006', 90),
  ('HM-NB-001', 35),  ('HM-NB-002', 60),  ('HM-NB-003', 80),
  ('HM-NB-004', 12),  ('HM-NB-005', 140),
  ('HM-AU-001', 100), ('HM-AU-002', 250), ('HM-AU-003', 45),
  ('HM-AU-004', 70),  ('HM-AU-005', 3),
  ('HM-TV-001', 25),  ('HM-TV-002', 55),  ('HM-TV-003', 18),
  ('HM-TV-004', 40),
  ('HM-BT-001', 30),  ('HM-BT-002', 42),  ('HM-BT-003', 65),
  ('HM-BT-004', 90),  ('HM-BT-005', 28),
  ('HM-HD-001', 110), ('HM-HD-002', 50),  ('HM-HD-003', 75),
  ('HM-HD-004', 130),
  ('HM-SP-101', 60),  ('HM-SP-102', 180), ('HM-SP-103', 22),
  ('HM-SP-104', 300),
  ('HM-BK-001', 400), ('HM-BK-002', 260), ('HM-BK-003', 210),
  ('HM-BK-004', 330)
) AS v(sku, available)
ON CONFLICT (sku) DO NOTHING;

-- +goose Down
DELETE FROM stock;
