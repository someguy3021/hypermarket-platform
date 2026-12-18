-- +goose Up
-- Self-serve promo banners (S7): merchants buy a carousel slot on the
-- storefront home. Impressions count banner serves, clicks count the CTA.
CREATE TABLE promo_banners (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    merchant_id uuid NOT NULL REFERENCES merchants (id),
    title       text NOT NULL,
    subtitle    text NOT NULL DEFAULT '',
    cta_href    text NOT NULL DEFAULT '/',
    color_from  text NOT NULL DEFAULT '#6366f1',
    color_to    text NOT NULL DEFAULT '#8b5cf6',
    active      boolean NOT NULL DEFAULT true,
    impressions bigint NOT NULL DEFAULT 0,
    clicks      bigint NOT NULL DEFAULT 0,
    created_at  timestamptz NOT NULL DEFAULT now()
);

-- The official store's demo banner, so the carousel shows the surface.
INSERT INTO promo_banners (merchant_id, title, subtitle, cta_href, color_from, color_to)
SELECT id, 'Гипермаркет технологий', 'Скидки недели на электронику — успей до воскресенья', '/sale', '#4f46e5', '#7c3aed'
  FROM merchants WHERE slug = 'hypermarket';

-- +goose Down
DROP TABLE IF EXISTS promo_banners;
