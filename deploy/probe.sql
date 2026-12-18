SELECT CASE WHEN boost_until > now() THEN boost_until::text ELSE '' END AS emitted,
       boost_until::text AS raw
  FROM products WHERE sku = 'HM-CPU-001';
