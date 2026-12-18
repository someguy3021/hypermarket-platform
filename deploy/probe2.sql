SELECT count(*) AS total,
       count(*) FILTER (WHERE boost_until > now()) AS boosted
  FROM products;

WITH served AS (
  SELECT id, boost_until > now() AS boosted, created_at
    FROM products
   ORDER BY COALESCE(boost_until > now(), false) DESC, created_at DESC, id DESC
   LIMIT 25
)
SELECT count(*) AS page1_fetched FROM served;
