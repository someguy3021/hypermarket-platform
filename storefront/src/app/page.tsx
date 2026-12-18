import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Typography from "@mui/material/Typography";
import NextLink from "next/link";
import { ProductCard } from "@/widgets/product-card";
import { RecentlyViewed } from "@/widgets/recently-viewed";
import { PromoCarousel } from "@/widgets/promo-carousel";
import { DegradedBanner } from "@/shared/ui";
import { fetchProducts } from "@/entities/product";

export default async function CatalogPage({
  searchParams,
}: {
  searchParams: Promise<{ cursor?: string }>;
}) {
  const { cursor } = await searchParams;

  let data;
  let failed = false;
  try {
    data = await fetchProducts(cursor, { boostFirst: !cursor });
  } catch {
    failed = true;
  }

  if (failed || !data) {
    return (
      <DegradedBanner>
        Витрина работает, но каталог временно недоступен. Обновите страницу
        позже — деградация BFF сработала так, как задумано.
      </DegradedBanner>
    );
  }

  return (
    <Box sx={{ display: "flex", flexDirection: "column", gap: 2.5 }}>
      <PromoCarousel />
      {data.degraded ? (
        <DegradedBanner>
          Каталог сейчас недоступен — показываем пустую витрину вместо ошибки.
        </DegradedBanner>
      ) : (
        <Box sx={{ display: "flex", alignItems: "baseline", justifyContent: "space-between" }}>
          <Typography variant="h5" component="h1" sx={{ fontWeight: 700 }}>
            Каталог
          </Typography>
          <Typography variant="body2" color="text.secondary">
            {data.items.length} товаров на странице
          </Typography>
        </Box>
      )}

      <Box
        sx={{
          display: "grid",
          gridTemplateColumns: { xs: "1fr 1fr", sm: "repeat(3, 1fr)", lg: "repeat(4, 1fr)" },
          gap: 2,
        }}
      >
        {data.items.map((product) => (
          <ProductCard key={product.id} product={product} />
        ))}
      </Box>

      <RecentlyViewed />

      {data.next_cursor ? (
        <Box sx={{ display: "flex", justifyContent: "center", pt: 1 }}>
          <Button
            component={NextLink}
            href={`/?cursor=${encodeURIComponent(data.next_cursor)}`}
            variant="outlined"
            size="large"
            sx={{ px: 6 }}
          >
            Показать ещё
          </Button>
        </Box>
      ) : null}
    </Box>
  );
}
