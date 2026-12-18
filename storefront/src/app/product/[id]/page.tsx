// Product card page (RSC): one product with its taxonomy attributes,
// price (promo-discounted when a campaign applies) and the cart button.
// 404 renders the "product vanished" state; gateway trouble degrades.

import Box from "@mui/material/Box";
import Breadcrumbs from "@mui/material/Breadcrumbs";
import Chip from "@mui/material/Chip";
import Divider from "@mui/material/Divider";
import Link from "@mui/material/Link";
import Paper from "@mui/material/Paper";
import Rating from "@mui/material/Rating";
import Typography from "@mui/material/Typography";
import NextLink from "next/link";
import { ProductCard } from "@/widgets/product-card";
import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { fetchProductByParam, fetchSimilar, fetchOrderedWith, TrackRecent, type Product } from "@/entities/product";
import { ProductGallery } from "@/entities/product/ui/ProductGallery";
import { fetchProductReviews, fetchProductRating, ReviewVoteButton } from "@/features/review";
import { formatPrice } from "@/shared/lib/money";

import { AddToCartButton } from "@/features/add-to-cart";
import { ProductQA, ReviewForm } from "@/features/review";
import { DegradedBanner } from "@/shared/ui";

function discountedMinor(price: Product["price"], percent: number): number {
  const base = price.minor_units;
  const full = base * percent;
  const discount = Math.floor(full / 100) + (full % 100 >= 50 ? 1 : 0);
  return base - discount;
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ id: string }>;
}): Promise<Metadata> {
  const { id } = await params;
  const product = await fetchProductByParam(id).catch(() => null);
  if (!product) {
    return { title: "Товар не найден — Hypermarket" };
  }
  return {
    title: `${product.title} — Hypermarket`,
    description: product.description,
    openGraph: {
      title: product.title,
      description: product.description,
      images: product.image_url ? [product.image_url] : undefined,
    },
  };
}

export default async function ProductPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  const product = await fetchProductByParam(id).catch(() => null);
  if (product === undefined) {
    notFound();
  }
  if (!product) {
    return (
      <Box sx={{ maxWidth: 640, mx: "auto", py: 6 }}>
        <DegradedBanner>
          Каталог сейчас недоступен — попробуйте обновить страницу позже.
        </DegradedBanner>
      </Box>
    );
  }

  const discounted = product.discount_percent
    ? discountedMinor(product.price, product.discount_percent)
    : undefined;

  // Reviews load best-effort: an unavailable reviews service never blocks
  // the product card itself.
  const [reviews, rating, similar, orderedWith] = await Promise.all([
    fetchProductReviews(product.sku).catch(() => null),
    fetchProductRating(product.sku).catch(() => null),
    fetchSimilar(product.id).catch(() => []),
    fetchOrderedWith(product.sku).catch(() => []),
  ]);

  return (
    <Box sx={{ display: "flex", flexDirection: "column", gap: 3 }}>
      <TrackRecent product={product} />
      <Breadcrumbs aria-label="breadcrumb" sx={{ fontSize: 14 }}>
        <Link component={NextLink} href="/search" underline="hover" color="text.secondary">
          Каталог
        </Link>
        <Typography color="text.secondary" sx={{ fontSize: 14 }}>
          {product.category}
        </Typography>
      </Breadcrumbs>

      <Box sx={{ display: "grid", gridTemplateColumns: { xs: "1fr", md: "1fr 1fr" }, gap: 3 }}>
        {product.image_url ? (
          <ProductGallery src={product.image_url} alt={product.title} />
        ) : null}

        <Box sx={{ display: "flex", flexDirection: "column", gap: 1.5 }}>
          <Typography variant="body2" color="text.secondary">
            {product.brand}
          </Typography>
          <Typography variant="h4" component="h1" sx={{ fontWeight: 700, lineHeight: 1.2 }}>
            {product.title}
          </Typography>
          {rating && rating.count > 0 ? (
            <Box sx={{ display: "flex", alignItems: "center", gap: 1 }}>
              <Rating value={rating.average} precision={0.1} readOnly size="small" />
              <Typography variant="body2" color="text.secondary">
                {rating.average.toFixed(1)} · {rating.count} отзыв
                {rating.count === 1 ? "" : rating.count < 5 ? "а" : "ов"}
              </Typography>
            </Box>
          ) : null}
          <Box sx={{ display: "flex", alignItems: "baseline", gap: 1.5, mt: 1 }}>
            {discounted !== undefined ? (
              <>
                <Typography variant="h4" sx={{ fontWeight: 900, color: "error.main" }}>
                  {formatPrice({
                    minor_units: discounted,
                    currency: product.price.currency,
                  })}
                </Typography>
                <Typography variant="body1" color="text.secondary" sx={{ textDecoration: "line-through" }}>
                  {formatPrice(product.price)}
                </Typography>
              </>
            ) : (
              <Typography variant="h4" sx={{ fontWeight: 900 }}>
                {formatPrice(product.price)}
              </Typography>
            )}
          </Box>
          {product.discount_percent ? (
            <Chip color="error" size="small" label={`Скидка −${product.discount_percent}% по акции`} sx={{ alignSelf: "flex-start" }} />
          ) : null}

          <Box sx={{ mt: 1.5 }}>
            <AddToCartButton sku={product.sku} />
          </Box>

          {/* Phase F lite: single-merchant storefront. A merchant entity
              with per-seller ratings arrives with the multi-merchant stage. */}
          <Paper variant="outlined" sx={{ borderRadius: 3, p: 1.5, mt: 1 }}>
            <Typography variant="body2">
              Продавец: <Box component="strong">Hypermarket</Box> — официальный
              магазин проекта
            </Typography>
            <Typography variant="caption" color="text.secondary">
              Возврат 14 дней · Гарантия качества · Работает с 2025 года
            </Typography>
          </Paper>

          {product.description ? (
            <Typography variant="body2" color="text.secondary" sx={{ pt: 1, lineHeight: 1.7 }}>
              {product.description}
            </Typography>
          ) : null}
        </Box>
      </Box>

      {product.attributes && product.attributes.length > 0 ? (
        <Paper variant="outlined" sx={{ borderRadius: 3, p: 3 }}>
          <Typography
            variant="caption"
            sx={{ fontWeight: 700, textTransform: "uppercase", letterSpacing: 1, color: "text.secondary" }}
          >
            Характеристики
          </Typography>
          <Box component="dl" sx={{ display: "grid", gridTemplateColumns: { xs: "1fr", sm: "1fr 1fr" }, columnGap: 4, mt: 1.5 }}>
            {product.attributes.map((a) => (
              <Box
                key={a.key}
                component="div"
                sx={{ display: "flex", alignItems: "baseline", justifyContent: "space-between", borderBottom: 1, borderStyle: "dashed", borderColor: "divider", py: 1 }}
              >
                <Box component="dt" sx={{ typography: "body2", color: "text.secondary" }}>
                  {a.title}
                </Box>
                <Box component="dd" sx={{ typography: "body2", fontWeight: 500, m: 0 }}>
                  {a.display}
                </Box>
              </Box>
            ))}
          </Box>
        </Paper>
      ) : null}

      <Paper variant="outlined" sx={{ borderRadius: 3, p: 3 }}>
        <Typography
          variant="caption"
          sx={{ fontWeight: 700, textTransform: "uppercase", letterSpacing: 1, color: "text.secondary" }}
        >
          Отзывы
        </Typography>
        {reviews && reviews.reviews.length > 0 ? (
          <Box component="ul" sx={{ listStyle: "none", p: 0, m: 0, mt: 2, display: "flex", flexDirection: "column", gap: 1.5 }}>
            {reviews.reviews.map((rv) => (
              <Box key={rv.id} component="li" sx={{ bgcolor: "background.default", borderRadius: 3, p: 2 }}>
                <Box sx={{ display: "flex", alignItems: "center", justifyContent: "space-between" }}>
                  <Box sx={{ display: "flex", alignItems: "center", gap: 1 }}>
                    <Typography variant="body2" sx={{ fontWeight: 700 }}>
                      {rv.author}
                    </Typography>
                    {rv.verified_buyer ? (
                      <Chip size="small" color="success" variant="outlined" label="Проверённый покупатель" />
                    ) : null}
                  </Box>
                  <Rating value={rv.rating} readOnly size="small" />
                </Box>
                <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5, lineHeight: 1.6 }}>
                  {rv.text}
                </Typography>
                <Box sx={{ display: "flex", alignItems: "center", justifyContent: "space-between", mt: 0.5 }}>
                  <Typography variant="caption" color="text.disabled">
                    {new Date(rv.created_at).toLocaleDateString("ru-RU", {
                      day: "numeric",
                      month: "long",
                      year: "numeric",
                    })}
                  </Typography>
                  <ReviewVoteButton reviewId={rv.id} count={rv.helpful_count ?? 0} />
                </Box>
              </Box>
            ))}
          </Box>
        ) : (
          <Typography variant="body2" color="text.secondary" sx={{ mt: 1.5 }}>
            {reviews
              ? "Отзывов пока нет — станьте первым!"
              : "Отзывы сейчас недоступны."}
          </Typography>
        )}
        <Divider sx={{ my: 2.5 }} />
        <ReviewForm sku={product.sku} />
      </Paper>

      <Paper variant="outlined" sx={{ borderRadius: 3, p: 3 }}>
        <ProductQA sku={product.sku} />
      </Paper>

      {orderedWith.length > 0 ? (
        <Box>
          <Typography variant="h6" sx={{ fontWeight: 700, mb: 1.5 }}>
            С этим товаром часто заказывают
          </Typography>
          <Box
            sx={{
              display: "grid",
              gridTemplateColumns: { xs: "1fr 1fr", sm: "repeat(3, 1fr)", lg: "repeat(5, 1fr)" },
              gap: 2,
            }}
          >
            {orderedWith.map((sp) => (
              <ProductCard key={sp.id} product={sp} />
            ))}
          </Box>
        </Box>
      ) : null}

      {similar.length > 0 ? (
        <Box>
          <Typography variant="h6" sx={{ fontWeight: 700, mb: 1.5 }}>
            Похожие товары
          </Typography>
          <Box
            sx={{
              display: "grid",
              gridTemplateColumns: { xs: "1fr 1fr", sm: "repeat(3, 1fr)", lg: "repeat(5, 1fr)" },
              gap: 2,
            }}
          >
            {similar.map((sp) => (
              <ProductCard key={sp.id} product={sp} />
            ))}
          </Box>
        </Box>
      ) : null}

      <script
        type="application/ld+json"
        dangerouslySetInnerHTML={{
          __html: JSON.stringify({
            "@context": "https://schema.org",
            "@type": "Product",
            name: product.title,
            description: product.description,
            image: product.image_url,
            brand: { "@type": "Brand", name: product.brand },
            sku: product.sku,
            ...(rating && rating.count > 0
              ? {
                  aggregateRating: {
                    "@type": "AggregateRating",
                    ratingValue: rating.average,
                    reviewCount: rating.count,
                  },
                }
              : {}),
            offers: {
              "@type": "Offer",
              price: (discounted ?? product.price.minor_units) / 100,
              priceCurrency: product.price.currency,
              availability: "https://schema.org/InStock",
            },
          }),
        }}
      />
    </Box>
  );
}
