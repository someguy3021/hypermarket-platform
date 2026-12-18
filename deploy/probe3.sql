-- Emulate the page-2 boost-first query with a b0 cursor (non-boosted last row).
SELECT id, sku, created_at, boost_until > now() AS boosted
  FROM products
 WHERE (COALESCE(boost_until > now(), false), created_at, id) < (false, '2026-12-01 00:00:00+00'::timestamptz, 'ffffffff-ffff-ffff-ffff-ffffffffffff')
 ORDER BY COALESCE(boost_until > now(), false) DESC, created_at DESC, id DESC
 LIMIT 5;

-- What does the LAST row of the page-1 ordering look like?
SELECT id, sku, created_at, boost_until > now() AS boosted
  FROM products
 ORDER BY COALESCE(boost_until > now(), false) DESC, created_at DESC, id DESC
 LIMIT 2 OFFSET 23;
