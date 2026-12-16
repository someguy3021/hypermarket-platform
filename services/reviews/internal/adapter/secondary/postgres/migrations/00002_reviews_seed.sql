-- +goose Up
-- Demo reviews for the storefront card pages: a handful per popular SKU so
-- the rating aggregates and the review list have content out of the box.
INSERT INTO reviews (sku, author, rating, text, created_at) VALUES
  ('HM-BM-001', 'Марина', 5, 'Коврик отличный — не скользит, вода впитывается мгновенно. Стирается легко.', now() - interval '9 days'),
  ('HM-BM-001', 'Олег', 4, 'Хороший размер и приятный ворс. Через месяц стирок чуть потускнел.', now() - interval '6 days'),
  ('HM-BM-002', 'Алина', 5, 'Симпатичный, в ванной смотрится дорого. Ножки-присоски держат крепко.', now() - interval '4 days'),
  ('HM-CPU-001', 'Дмитрий', 5, 'Буст держит стабильно, в играх не троттлит. Комплектный кулер шумноват.', now() - interval '12 days'),
  ('HM-CPU-001', 'Игорь', 4, 'За эти деньги — топ. Память XMP завёлся без проблем.', now() - interval '7 days'),
  ('HM-AU-001', 'Настя', 5, 'Шумодав волшебный: метро и офис исчезают. Автономия как заявлено.', now() - interval '5 days'),
  ('HM-AU-001', 'Владимир', 4, 'Звук тёплый, посадка удобная. Кейс царапается — берите чехол.', now() - interval '2 days'),
  ('HM-NB-001', 'Сергей', 5, 'Тянет монтаж в полную тишину: кулеры почти неслышны. Экран яркий, батарея держит день.', now() - interval '10 days'),
  ('HM-NB-001', 'Полина', 4, 'Лёгкий и тихий. Хотелось бы второй слот памяти.', now() - interval '3 days'),
  ('HM-SP-001', 'Артём', 5, 'Камера ночью — просто вау. Автономия полтора дня активного юза.', now() - interval '8 days'),
  ('HM-TV-001', 'Ксения', 5, 'Картинка как в кинотеатре, интерфейс не тормозит. Пульт с подсветкой.', now() - interval '11 days'),
  ('HM-GPU-001', 'Никита', 5, '4K на ультрах без компромиссов. Радиатор громадный — проверяйте корпус.', now() - interval '6 days');

INSERT INTO product_ratings (sku, sum, count)
SELECT sku, sum(rating), count(*) FROM reviews GROUP BY sku;

-- +goose Down
DELETE FROM product_ratings WHERE sku IN (
  'HM-BM-001','HM-BM-002','HM-CPU-001','HM-AU-001','HM-NB-001','HM-SP-001','HM-TV-001','HM-GPU-001'
);
DELETE FROM reviews WHERE sku IN (
  'HM-BM-001','HM-BM-002','HM-CPU-001','HM-AU-001','HM-NB-001','HM-SP-001','HM-TV-001','HM-GPU-001'
);
