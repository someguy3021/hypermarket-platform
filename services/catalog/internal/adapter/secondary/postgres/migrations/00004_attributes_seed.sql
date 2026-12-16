-- +goose Up
-- Category tree, attribute templates (Ozon-style) and attribute values for
-- the demo assortment; plus the bathroom-mats demo category and the PC
-- component assortment that the phase-2 build validator works on.
-- Single-run migration like 00002_seed: references are by slug/sku.

-- ---- category tree -------------------------------------------------------
INSERT INTO categories (slug, title) VALUES
  ('smartphones', 'Смартфоны'),
  ('laptops', 'Ноутбуки'),
  ('headphones', 'Наушники'),
  ('tvs', 'Телевизоры'),
  ('appliances', 'Бытовая техника'),
  ('home', 'Товары для дома'),
  ('sport', 'Спорт'),
  ('books', 'Книги'),
  ('bathroom', 'Товары для ванной'),
  ('pc-parts', 'Комплектующие ПК');

INSERT INTO categories (slug, title, parent_id)
SELECT 'bath-mats', 'Коврики для ванной', c.id FROM categories c WHERE c.slug = 'bathroom'
UNION ALL
SELECT 'cpu', 'Процессоры', c.id FROM categories c WHERE c.slug = 'pc-parts'
UNION ALL
SELECT 'gpu', 'Видеокарты', c.id FROM categories c WHERE c.slug = 'pc-parts'
UNION ALL
SELECT 'motherboards', 'Материнские платы', c.id FROM categories c WHERE c.slug = 'pc-parts'
UNION ALL
SELECT 'ram', 'Оперативная память', c.id FROM categories c WHERE c.slug = 'pc-parts'
UNION ALL
SELECT 'psu', 'Блоки питания', c.id FROM categories c WHERE c.slug = 'pc-parts'
UNION ALL
SELECT 'ssd', 'Накопители SSD', c.id FROM categories c WHERE c.slug = 'pc-parts'
UNION ALL
SELECT 'cases', 'Корпуса', c.id FROM categories c WHERE c.slug = 'pc-parts';

-- Link existing products to tree nodes by their flat category title.
UPDATE products p
SET category_id = c.id
FROM categories c
WHERE c.title = p.category AND p.category_id IS NULL;

-- ---- attribute templates -------------------------------------------------
INSERT INTO attribute_defs (category_id, key, title, type, unit, filterable, enum_values)
SELECT c.id, v.* FROM categories c
JOIN (VALUES
  ('screen_in', 'Диагональ экрана', 'number', '"', true, '{}'::text[]),
  ('storage_gb', 'Встроенная память', 'number', 'ГБ', true, '{}'::text[]),
  ('os', 'Операционная система', 'enum', '', true,
   '{"Android","iOS"}'::text[])
) v(key, title, type, unit, filterable, enum_values) ON c.slug = 'smartphones'
UNION ALL
SELECT c.id, v.* FROM categories c
JOIN (VALUES
  ('screen_in', 'Диагональ экрана', 'number', '"', true, '{}'::text[]),
  ('ram_gb', 'Оперативная память', 'number', 'ГБ', true, '{}'::text[])
) v(key, title, type, unit, filterable, enum_values) ON c.slug = 'laptops'
UNION ALL
SELECT c.id, v.* FROM categories c
JOIN (VALUES
  ('form', 'Форм-фактор', 'enum', '', true,
   '{"накладные","TWS","геймерские"}'::text[])
) v(key, title, type, unit, filterable, enum_values) ON c.slug = 'headphones'
UNION ALL
SELECT c.id, v.* FROM categories c
JOIN (VALUES
  ('screen_in', 'Диагональ экрана', 'number', '"', true, '{}'::text[]),
  ('smart_tv', 'Smart TV', 'bool', '', true, '{}'::text[])
) v(key, title, type, unit, filterable, enum_values) ON c.slug = 'tvs'
UNION ALL
SELECT c.id, v.* FROM categories c
JOIN (VALUES
  ('material', 'Материал', 'enum', '', true,
   '{"ПВХ","Микрофибра","Резина","Акрил"}'::text[]),
  ('length_cm', 'Длина', 'number', 'см', true, '{}'::text[]),
  ('width_cm', 'Ширина', 'number', 'см', true, '{}'::text[]),
  ('non_slip', 'Нескользящий', 'bool', '', true, '{}'::text[])
) v(key, title, type, unit, filterable, enum_values) ON c.slug = 'bath-mats'
UNION ALL
SELECT c.id, v.* FROM categories c
JOIN (VALUES
  ('socket', 'Сокет', 'enum', '', true, '{"AM5","LGA1700","AM4"}'::text[]),
  ('tdp_w', 'Теплопакет (TDP)', 'number', 'Вт', true, '{}'::text[]),
  ('cores', 'Число ядер', 'number', '', true, '{}'::text[])
) v(key, title, type, unit, filterable, enum_values) ON c.slug = 'cpu'
UNION ALL
SELECT c.id, v.* FROM categories c
JOIN (VALUES
  ('pcie', 'Версия PCIe', 'enum', '', true, '{"PCIe 4.0","PCIe 5.0"}'::text[]),
  ('tdp_w', 'Потребление', 'number', 'Вт', true, '{}'::text[]),
  ('length_mm', 'Длина', 'number', 'мм', true, '{}'::text[])
) v(key, title, type, unit, filterable, enum_values) ON c.slug = 'gpu'
UNION ALL
SELECT c.id, v.* FROM categories c
JOIN (VALUES
  ('socket', 'Сокет', 'enum', '', true, '{"AM5","LGA1700"}'::text[]),
  ('ram_type', 'Тип памяти', 'enum', '', true, '{"DDR4","DDR5"}'::text[]),
  ('form_factor', 'Форм-фактор', 'enum', '', true,
   '{"ATX","mATX","Mini-ITX"}'::text[])
) v(key, title, type, unit, filterable, enum_values) ON c.slug = 'motherboards'
UNION ALL
SELECT c.id, v.* FROM categories c
JOIN (VALUES
  ('ram_type', 'Тип памяти', 'enum', '', true, '{"DDR4","DDR5"}'::text[]),
  ('capacity_gb', 'Объём', 'number', 'ГБ', true, '{}'::text[]),
  ('modules', 'Модулей в комплекте', 'number', '', true, '{}'::text[])
) v(key, title, type, unit, filterable, enum_values) ON c.slug = 'ram'
UNION ALL
SELECT c.id, v.* FROM categories c
JOIN (VALUES
  ('psu_w', 'Мощность', 'number', 'Вт', true, '{}'::text[]),
  ('cert', 'Сертификат', 'enum', '', true, '{"80+ Bronze","80+ Gold"}'::text[])
) v(key, title, type, unit, filterable, enum_values) ON c.slug = 'psu'
UNION ALL
SELECT c.id, v.* FROM categories c
JOIN (VALUES
  ('form_factor', 'Форм-фактор', 'enum', '', true, '{"M.2","2.5\""}'::text[]),
  ('capacity_gb', 'Объём', 'number', 'ГБ', true, '{}'::text[])
) v(key, title, type, unit, filterable, enum_values) ON c.slug = 'ssd'
UNION ALL
SELECT c.id, v.* FROM categories c
JOIN (VALUES
  ('form_factor', 'Форм-фактор', 'enum', '', true,
   '{"ATX","mATX","Mini-ITX"}'::text[]),
  ('gpu_max_mm', 'Макс. длина видеокарты', 'number', 'мм', true, '{}'::text[])
) v(key, title, type, unit, filterable, enum_values) ON c.slug = 'cases';

-- ---- attribute values on the existing assortment -------------------------
-- (defs are referenced by (category slug, key); values by product sku)
INSERT INTO product_attributes (product_id, attribute_def_id, value_number)
SELECT p.id, d.id, v.num
FROM (VALUES
  ('HM-SP-001', 'screen_in', 6.7), ('HM-SP-001', 'storage_gb', 256.0), ('HM-SP-001', 'os', NULL),
  ('HM-SP-002', 'screen_in', 6.1), ('HM-SP-002', 'storage_gb', 128.0), ('HM-SP-002', 'os', NULL),
  ('HM-SP-003', 'screen_in', 7.9), ('HM-SP-003', 'storage_gb', 512.0), ('HM-SP-003', 'os', NULL),
  ('HM-SP-004', 'screen_in', 6.5), ('HM-SP-004', 'storage_gb', 64.0),  ('HM-SP-004', 'os', NULL),
  ('HM-SP-005', 'screen_in', 6.4), ('HM-SP-005', 'storage_gb', 128.0), ('HM-SP-005', 'os', NULL),
  ('HM-SP-006', 'screen_in', 6.1), ('HM-SP-006', 'storage_gb', 128.0), ('HM-SP-006', 'os', NULL),
  ('HM-NB-001', 'screen_in', 14.0), ('HM-NB-001', 'ram_gb', 16.0),
  ('HM-NB-002', 'screen_in', 13.0), ('HM-NB-002', 'ram_gb', 16.0),
  ('HM-NB-003', 'screen_in', 15.0), ('HM-NB-003', 'ram_gb', 16.0),
  ('HM-NB-004', 'screen_in', 16.0), ('HM-NB-004', 'ram_gb', 32.0),
  ('HM-NB-005', 'screen_in', 14.0), ('HM-NB-005', 'ram_gb', 8.0),
  ('HM-TV-001', 'screen_in', 55.0), ('HM-TV-001', 'smart_tv', NULL),
  ('HM-TV-002', 'screen_in', 43.0), ('HM-TV-002', 'smart_tv', NULL),
  ('HM-TV-003', 'screen_in', 65.0), ('HM-TV-003', 'smart_tv', NULL),
  ('HM-TV-004', 'screen_in', 32.0), ('HM-TV-004', 'smart_tv', NULL)
) v(sku, key, num)
JOIN products p ON p.sku = v.sku
JOIN attribute_defs d ON d.key = v.key
JOIN categories c ON c.id = d.category_id
JOIN categories pc ON pc.id = p.category_id AND pc.slug = CASE v.sku
  WHEN 'HM-TV-001' THEN 'tvs' WHEN 'HM-TV-002' THEN 'tvs'
  WHEN 'HM-TV-003' THEN 'tvs' WHEN 'HM-TV-004' THEN 'tvs'
  ELSE CASE WHEN v.sku LIKE 'HM-SP-%' THEN 'smartphones' ELSE 'laptops' END
END
WHERE v.num IS NOT NULL;

INSERT INTO product_attributes (product_id, attribute_def_id, value_bool)
SELECT p.id, d.id, true
FROM (VALUES ('HM-TV-001'), ('HM-TV-002'), ('HM-TV-003')) v(sku)
JOIN products p ON p.sku = v.sku
JOIN attribute_defs d ON d.key = 'smart_tv'
JOIN categories c ON c.slug = 'tvs';

INSERT INTO product_attributes (product_id, attribute_def_id, value_string)
SELECT p.id, d.id, v.val
FROM (VALUES
  ('HM-SP-001', 'os', 'iOS'), ('HM-SP-002', 'os', 'iOS'), ('HM-SP-003', 'os', 'Android'),
  ('HM-SP-004', 'os', 'Android'), ('HM-SP-005', 'os', 'Android'), ('HM-SP-006', 'os', 'Android'),
  ('HM-AU-001', 'form', 'накладные'), ('HM-AU-002', 'form', 'TWS'),
  ('HM-AU-003', 'form', 'накладные'), ('HM-AU-004', 'form', 'геймерские'),
  ('HM-AU-005', 'form', 'TWS')
) v(sku, key, val)
JOIN products p ON p.sku = v.sku
JOIN attribute_defs d ON d.key = v.key
JOIN categories c ON c.id = d.category_id
JOIN categories pc ON pc.id = p.category_id
  AND pc.slug = CASE WHEN v.sku LIKE 'HM-SP-%' THEN 'smartphones' ELSE 'headphones' END;

-- ---- bathroom mats (the assistant's demo scenario) -----------------------
INSERT INTO products (sku, title, description, brand, category, category_id, price_minor, currency, created_at)
SELECT v.sku, v.title, v.descr, v.brand, 'Товары для ванной', c.id, v.price_minor, 'RUB',
       now() - row_number() OVER () * interval '17 minutes'
FROM (VALUES
  ('HM-BM-001', 'Коврик для ванной AquaStep 50x80 см, серый',
   'Нескользящий коврик из ПВХ с текстурой «вкрапления», быстро сохнет',
   'AquaStep', 69000),
  ('HM-BM-002', 'Коврик для ванной SoftStep 60x90 см, микрофибра',
   'Мягкий ворс, прорезиненная основа, машинная стирка',
   'SoftStep', 119000),
  ('HM-BM-003', 'Коврик для ванной AquaKids 40x60 см, резина',
   'Детский нескользящий коврик с присосками, яркая морская расцветка',
   'AquaKids', 49000),
  ('HM-BM-004', 'Коврик для ванной WoodLook 60x40 см',
   'ПВХ под светлое дерево, дренажные отверстия, для душевой кабины',
   'AquaStep', 79000)
) v(sku, title, descr, brand, price_minor)
JOIN categories c ON c.slug = 'bath-mats';

INSERT INTO product_attributes (product_id, attribute_def_id, value_string, value_number, value_bool)
SELECT p.id, d.id,
       CASE v.key WHEN 'material' THEN v.str END,
       CASE v.key WHEN 'length_cm' THEN v.num WHEN 'width_cm' THEN v.num END,
       CASE v.key WHEN 'non_slip' THEN v.num > 0 END
FROM (VALUES
  ('HM-BM-001', 'material', 'ПВХ', 80, 0), ('HM-BM-001', 'length_cm', NULL, 80, 0),
  ('HM-BM-001', 'width_cm', NULL, 50, 0), ('HM-BM-001', 'non_slip', NULL, 1, 0),
  ('HM-BM-002', 'material', 'Микрофибра', NULL, 0), ('HM-BM-002', 'length_cm', NULL, 90, 0),
  ('HM-BM-002', 'width_cm', NULL, 60, 0), ('HM-BM-002', 'non_slip', NULL, 1, 0),
  ('HM-BM-003', 'material', 'Резина', NULL, 0), ('HM-BM-003', 'length_cm', NULL, 60, 0),
  ('HM-BM-003', 'width_cm', NULL, 40, 0), ('HM-BM-003', 'non_slip', NULL, 1, 0),
  ('HM-BM-004', 'material', 'ПВХ', NULL, 0), ('HM-BM-004', 'length_cm', NULL, 60, 0),
  ('HM-BM-004', 'width_cm', NULL, 40, 0), ('HM-BM-004', 'non_slip', NULL, 1, 0)
) v(sku, key, str, num, skip)
JOIN products p ON p.sku = v.sku
JOIN attribute_defs d ON d.key = v.key
JOIN categories c ON c.slug = 'bath-mats' AND c.id = d.category_id;

-- ---- PC components (phase-2 build validator data) ------------------------
INSERT INTO products (sku, title, description, brand, category, category_id, price_minor, currency, created_at)
SELECT v.sku, v.title, v.descr, v.brand, 'Комплектующие ПК', c.id, v.price_minor, 'RUB',
       now() - row_number() OVER () * interval '11 minutes'
FROM (VALUES
  ('HM-CPU-001', 'Процессор Astral R7 8 ядер AM5', '8 ядер / 16 потоков, 4.5 ГГц буст, TDP 105 Вт', 'Astral', 2799000),
  ('HM-CPU-002', 'Процессор Astral R5 6 ядер AM5', '6 ядер / 12 потоков, 4.2 ГГц буст, TDP 65 Вт', 'Astral', 1699000),
  ('HM-CPU-003', 'Процессор Astral R3 4 ядра AM4', '4 ядра / 8 потоков, 3.8 ГГц, TDP 65 Вт', 'Astral', 799000),
  ('HM-CPU-004', 'Процессор Nexion i5 10 ядер LGA1700', '10 ядер / 16 потоков, 4.6 ГГц буст, TDP 125 Вт', 'Nexion', 2199000),
  ('HM-CPU-005', 'Процессор Nexion i7 12 ядер LGA1700', '12 ядер / 20 потоков, 5.0 ГГц буст, TDP 125 Вт', 'Nexion', 3799000),
  ('HM-CPU-006', 'Процессор Nexion i3 4 ядра LGA1700', '4 ядра / 8 потоков, 4.3 ГГц, TDP 58 Вт', 'Nexion', 899000),
  ('HM-GPU-001', 'Видеокарта Pixelforge RTX-класс 12 ГБ', 'PCIe 4.0, TDP 180 Вт, длина 280 мм, трассировка', 'Pixelforge', 4999000),
  ('HM-GPU-002', 'Видеокарта Pixelforge RTX-флагман 16 ГБ', 'PCIe 4.0, TDP 285 Вт, длина 320 мм, 4K', 'Pixelforge', 9499000),
  ('HM-GPU-003', 'Видеокарта Pixelforge Starter 8 ГБ', 'PCIe 4.0, TDP 130 Вт, длина 240 мм', 'Pixelforge', 2499000),
  ('HM-GPU-004', 'Видеокарта Vertexon RX-класс 16 ГБ', 'PCIe 5.0, TDP 260 Вт, длина 310 мм', 'Vertexon', 7499000),
  ('HM-GPU-005', 'Видеокарта Vertexon RX-компакт 8 ГБ', 'PCIe 4.0, TDP 120 Вт, длина 200 мм, для SFF', 'Vertexon', 2699000),
  ('HM-MB-001', 'Материнская плата AstralBoard X670 AM5 ATX', 'Socket AM5, DDR5, PCIe 5.0, 4 слота памяти', 'AstralBoard', 2499000),
  ('HM-MB-002', 'Материнская плата AstralBoard B650 AM5 mATX', 'Socket AM5, DDR5, PCIe 4.0, компактная', 'AstralBoard', 1399000),
  ('HM-MB-003', 'Материнская плата NexionBoard Z790 LGA1700 ATX', 'Socket LGA1700, DDR5, разгон памяти', 'NexionBoard', 2299000),
  ('HM-MB-004', 'Материнская плата NexionBoard B760 LGA1700 mATX', 'Socket LGA1700, DDR4, рабочий вариант', 'NexionBoard', 999000),
  ('HM-MB-005', 'Материнская плата MiniBoard B650 AM5 Mini-ITX', 'Socket AM5, DDR5, для компактных сборок', 'MiniBoard', 1599000),
  ('HM-RM-001', 'Оперативная память Kvant DDR5 32 ГБ (2x16)', 'DDR5-6000, CL30, низкий профиль', 'Kvant', 999000),
  ('HM-RM-002', 'Оперативная память Kvant DDR5 16 ГБ (2x8)', 'DDR5-5600, CL36', 'Kvant', 549000),
  ('HM-RM-003', 'Оперативная память Kvant DDR4 16 ГБ (2x8)', 'DDR4-3200, CL16, для B760 DDR4', 'Kvant', 349000),
  ('HM-RM-004', 'Оперативная память TitanRAM DDR4 32 ГБ (2x16)', 'DDR4-3600, CL18, радиаторы', 'TitanRAM', 599000),
  ('HM-RM-005', 'Оперативная память TitanRAM DDR5 64 ГБ (2x32)', 'DDR5-6000, CL30, для рабочих станций', 'TitanRAM', 1899000),
  ('HM-PS-001', 'Блок питания VoltCore 750 Вт, 80+ Gold', 'Модульный, полный набор кабелей, 10 лет гарантии', 'VoltCore', 899000),
  ('HM-PS-002', 'Блок питания VoltCore 650 Вт, 80+ Bronze', 'Модульный, тихий вентилятор 120 мм', 'VoltCore', 549000),
  ('HM-PS-003', 'Блок питания VoltCore 550 Вт, 80+ Bronze', 'Базовый блок для офисных сборок', 'VoltCore', 399000),
  ('HM-PS-004', 'Блок питания VoltCore 1000 Вт, 80+ Gold', 'ATX 3.0, 12VHPWR, для флагманских GPU', 'VoltCore', 1499000),
  ('HM-SS-001', 'Накопитель SSD Kvant M.2 1 ТБ PCIe 4.0', '7000/6000 МБ/с, DRAM-кэш, радиатор', 'Kvant', 799000),
  ('HM-SS-002', 'Накопитель SSD Kvant M.2 512 ГБ PCIe 4.0', '4800/3200 МБ/с, бюджетный NVMe', 'Kvant', 399000),
  ('HM-SS-003', 'Накопитель SSD Kvant M.2 2 ТБ PCIe 4.0', '7000/6500 МБ/с, для игровых библиотек', 'Kvant', 1499000),
  ('HM-SS-004', 'Накопитель SSD VaultBox 2.5" 1 ТБ SATA', '560/530 МБ/с, для старых сборок и NAS', 'VaultBox', 599000),
  ('HM-SS-005', 'Накопитель SSD VaultBox 2.5" 480 ГБ SATA', '550/500 МБ/с, офисный вариант', 'VaultBox', 329000),
  ('HM-CS-001', 'Корпус AeroFrame Tower ATX, чёрный', 'ATX/mATX/ITX, видеокарта до 360 мм, 4 вентилятора', 'AeroFrame', 699000),
  ('HM-CS-002', 'Корпус AeroFrame Mid mATX, белый', 'mATX, видеокарта до 280 мм, сетка спереди', 'AeroFrame', 449000),
  ('HM-CS-003', 'Корпус AeroFrame Compact Mini-ITX', 'Mini-ITX, видеокарта до 210 мм, SFF-сборка', 'AeroFrame', 599000),
  ('HM-CS-004', 'Корпус AeroFrame Tower ATX, металл и стекло', 'ATX, видеокарта до 340 мм, закалённое стекло', 'AeroFrame', 899000)
) v(sku, title, descr, brand, price_minor)
JOIN categories c ON c.slug = CASE
  WHEN v.sku LIKE 'HM-CPU-%' THEN 'cpu'
  WHEN v.sku LIKE 'HM-GPU-%' THEN 'gpu'
  WHEN v.sku LIKE 'HM-MB-%' THEN 'motherboards'
  WHEN v.sku LIKE 'HM-RM-%' THEN 'ram'
  WHEN v.sku LIKE 'HM-PS-%' THEN 'psu'
  WHEN v.sku LIKE 'HM-SS-%' THEN 'ssd'
  ELSE 'cases'
END;

INSERT INTO product_attributes (product_id, attribute_def_id, value_string, value_number)
SELECT p.id, d.id,
       CASE v.key WHEN 'socket' THEN v.str WHEN 'pcie' THEN v.str
            WHEN 'ram_type' THEN v.str WHEN 'form_factor' THEN v.str
            WHEN 'cert' THEN v.str END,
       CASE v.key WHEN 'tdp_w' THEN v.num WHEN 'cores' THEN v.num
            WHEN 'length_mm' THEN v.num WHEN 'capacity_gb' THEN v.num
            WHEN 'modules' THEN v.num WHEN 'psu_w' THEN v.num
            WHEN 'gpu_max_mm' THEN v.num END
FROM (VALUES
  ('HM-CPU-001', 'socket', 'AM5', NULL),    ('HM-CPU-001', 'tdp_w', NULL, 105), ('HM-CPU-001', 'cores', NULL, 8),
  ('HM-CPU-002', 'socket', 'AM5', NULL),    ('HM-CPU-002', 'tdp_w', NULL, 65),  ('HM-CPU-002', 'cores', NULL, 6),
  ('HM-CPU-003', 'socket', 'AM4', NULL),    ('HM-CPU-003', 'tdp_w', NULL, 65),  ('HM-CPU-003', 'cores', NULL, 4),
  ('HM-CPU-004', 'socket', 'LGA1700', NULL),('HM-CPU-004', 'tdp_w', NULL, 125), ('HM-CPU-004', 'cores', NULL, 10),
  ('HM-CPU-005', 'socket', 'LGA1700', NULL),('HM-CPU-005', 'tdp_w', NULL, 125), ('HM-CPU-005', 'cores', NULL, 12),
  ('HM-CPU-006', 'socket', 'LGA1700', NULL),('HM-CPU-006', 'tdp_w', NULL, 58),  ('HM-CPU-006', 'cores', NULL, 4),
  ('HM-GPU-001', 'pcie', 'PCIe 4.0', NULL), ('HM-GPU-001', 'tdp_w', NULL, 180), ('HM-GPU-001', 'length_mm', NULL, 280),
  ('HM-GPU-002', 'pcie', 'PCIe 4.0', NULL), ('HM-GPU-002', 'tdp_w', NULL, 285), ('HM-GPU-002', 'length_mm', NULL, 320),
  ('HM-GPU-003', 'pcie', 'PCIe 4.0', NULL), ('HM-GPU-003', 'tdp_w', NULL, 130), ('HM-GPU-003', 'length_mm', NULL, 240),
  ('HM-GPU-004', 'pcie', 'PCIe 5.0', NULL), ('HM-GPU-004', 'tdp_w', NULL, 260), ('HM-GPU-004', 'length_mm', NULL, 310),
  ('HM-GPU-005', 'pcie', 'PCIe 4.0', NULL), ('HM-GPU-005', 'tdp_w', NULL, 120), ('HM-GPU-005', 'length_mm', NULL, 200),
  ('HM-MB-001', 'socket', 'AM5', NULL),    ('HM-MB-001', 'ram_type', 'DDR5', NULL), ('HM-MB-001', 'form_factor', 'ATX', NULL),
  ('HM-MB-002', 'socket', 'AM5', NULL),    ('HM-MB-002', 'ram_type', 'DDR5', NULL), ('HM-MB-002', 'form_factor', 'mATX', NULL),
  ('HM-MB-003', 'socket', 'LGA1700', NULL),('HM-MB-003', 'ram_type', 'DDR5', NULL), ('HM-MB-003', 'form_factor', 'ATX', NULL),
  ('HM-MB-004', 'socket', 'LGA1700', NULL),('HM-MB-004', 'ram_type', 'DDR4', NULL), ('HM-MB-004', 'form_factor', 'mATX', NULL),
  ('HM-MB-005', 'socket', 'AM5', NULL),    ('HM-MB-005', 'ram_type', 'DDR5', NULL), ('HM-MB-005', 'form_factor', 'Mini-ITX', NULL),
  ('HM-RM-001', 'ram_type', 'DDR5', NULL), ('HM-RM-001', 'capacity_gb', NULL, 32), ('HM-RM-001', 'modules', NULL, 2),
  ('HM-RM-002', 'ram_type', 'DDR5', NULL), ('HM-RM-002', 'capacity_gb', NULL, 16), ('HM-RM-002', 'modules', NULL, 2),
  ('HM-RM-003', 'ram_type', 'DDR4', NULL), ('HM-RM-003', 'capacity_gb', NULL, 16), ('HM-RM-003', 'modules', NULL, 2),
  ('HM-RM-004', 'ram_type', 'DDR4', NULL), ('HM-RM-004', 'capacity_gb', NULL, 32), ('HM-RM-004', 'modules', NULL, 2),
  ('HM-RM-005', 'ram_type', 'DDR5', NULL), ('HM-RM-005', 'capacity_gb', NULL, 64), ('HM-RM-005', 'modules', NULL, 2),
  ('HM-PS-001', 'psu_w', NULL, 750),  ('HM-PS-001', 'cert', '80+ Gold', NULL),
  ('HM-PS-002', 'psu_w', NULL, 650),  ('HM-PS-002', 'cert', '80+ Bronze', NULL),
  ('HM-PS-003', 'psu_w', NULL, 550),  ('HM-PS-003', 'cert', '80+ Bronze', NULL),
  ('HM-PS-004', 'psu_w', NULL, 1000), ('HM-PS-004', 'cert', '80+ Gold', NULL),
  ('HM-SS-001', 'form_factor', 'M.2', NULL), ('HM-SS-001', 'capacity_gb', NULL, 1024),
  ('HM-SS-002', 'form_factor', 'M.2', NULL), ('HM-SS-002', 'capacity_gb', NULL, 512),
  ('HM-SS-003', 'form_factor', 'M.2', NULL), ('HM-SS-003', 'capacity_gb', NULL, 2048),
  ('HM-SS-004', 'form_factor', '2.5"', NULL), ('HM-SS-004', 'capacity_gb', NULL, 1024),
  ('HM-SS-005', 'form_factor', '2.5"', NULL), ('HM-SS-005', 'capacity_gb', NULL, 480),
  ('HM-CS-001', 'form_factor', 'ATX', NULL), ('HM-CS-001', 'gpu_max_mm', NULL, 360),
  ('HM-CS-002', 'form_factor', 'mATX', NULL), ('HM-CS-002', 'gpu_max_mm', NULL, 280),
  ('HM-CS-003', 'form_factor', 'Mini-ITX', NULL), ('HM-CS-003', 'gpu_max_mm', NULL, 210),
  ('HM-CS-004', 'form_factor', 'ATX', NULL), ('HM-CS-004', 'gpu_max_mm', NULL, 340)
) v(sku, key, str, num)
JOIN products p ON p.sku = v.sku
JOIN attribute_defs d ON d.key = v.key
JOIN categories c ON c.id = d.category_id;

-- +goose Down
DELETE FROM products WHERE sku LIKE 'HM-BM-%' OR sku LIKE 'HM-CPU-%'
  OR sku LIKE 'HM-GPU-%' OR sku LIKE 'HM-MB-%' OR sku LIKE 'HM-RM-%'
  OR sku LIKE 'HM-PS-%' OR sku LIKE 'HM-SS-%' OR sku LIKE 'HM-CS-%';
UPDATE products SET category_id = NULL;
DELETE FROM product_attributes;
DELETE FROM attribute_defs;
DELETE FROM categories;
