import Box from "@mui/material/Box";
import Chip from "@mui/material/Chip";
import Typography from "@mui/material/Typography";
import type { Metadata } from "next";

import { ProductCard } from "@/widgets/product-card";
import { DegradedBanner } from "@/shared/ui";
import { fetchProducts } from "@/entities/product";

export const metadata: Metadata = {
  title: "Скидки дня — Hypermarket",
  robots: { index: true },
};

// Sale landing (phase G): everything currently discounted, aggregated from
// the first catalog pages.
export default async function SalePage() {
  const pages = await Promise.all(
    [undefined, "1", "2", "3"].map((c) =>
      fetchProducts(c)
        .then((d) => (d && !d.degraded ? d.items : []))
        .catch(() => [] as never),
    ),
  );
  const all = pages.flat();
  const discounted = all.filter((p) => p.discount_percent);
  const unique = [...new Map(discounted.map((p) => [p.id, p])).values()];

  return (
    <Box sx={{ display: "flex", flexDirection: "column", gap: 2.5 }}>
      <Box sx={{ display: "flex", alignItems: "center", gap: 1.5 }}>
        <Typography variant="h4" sx={{ fontWeight: 900 }}>
          Скидки дня
        </Typography>
        <Chip color="error" label="акции заканчиваются в 00:00" />
      </Box>
      {unique.length === 0 ? (
        <DegradedBanner>
          Сейчас активных акций не найдено — загляните позже или откройте каталог.
        </DegradedBanner>
      ) : (
        <Box
          sx={{
            display: "grid",
            gridTemplateColumns: { xs: "1fr 1fr", sm: "repeat(3, 1fr)", lg: "repeat(4, 1fr)" },
            gap: 2,
          }}
        >
          {unique.map((p) => (
            <ProductCard key={p.id} product={p} />
          ))}
        </Box>
      )}
    </Box>
  );
}
