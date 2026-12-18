import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Card from "@mui/material/Card";
import Chip from "@mui/material/Chip";
import Link from "@mui/material/Link";
import Typography from "@mui/material/Typography";
import NextLink from "next/link";
import type { Product } from "@/entities/product";
import { formatPrice, hueFromString } from "@/shared/lib/money";
import { productHref } from "@/shared/lib/slug";

function discountedMinor(price: Product["price"], percent: number): number {
  const base = price.minor_units;
  const full = base * percent;
  const discount = Math.floor(full / 100) + (full % 100 >= 50 ? 1 : 0);
  return base - discount;
}
import { AddToCartButton } from "@/features/add-to-cart";
import { CardActions } from "@/widgets/product-card/ui/CardActions";

export function ProductCard({ product }: { product: Product }) {
  const hue = hueFromString(product.sku);
  return (
    <Card
      component="article"
      variant="outlined"
      sx={[
        {
          display: "flex",
          flexDirection: "column",
          overflow: "hidden",
          borderColor: "divider",
          transition: "box-shadow .2s, border-color .2s",
        },
        {
          "&:hover": { boxShadow: 6, borderColor: "primary.main" },
        },
      ]}
    >
      <Box
        sx={{
          position: "relative",
          aspectRatio: "1 / 1",
          background: `linear-gradient(135deg, hsl(${hue} 70% 88%), hsl(${
            (hue + 40) % 360
          } 70% 76%))`,
        }}
      >
        <CardActions product={product} />
        {/* Seeded category artwork; real photos replace it via media/upload. */}
        {product.image_url ? (
          // eslint-disable-next-line @next/next/no-img-element
          <Box
            component="img"
            src={product.image_url}
            alt={product.title}
            loading="lazy"
            sx={{ position: "absolute", inset: 0, width: "100%", height: "100%", objectFit: "cover" }}
          />
        ) : (
          <Typography
            sx={{
              position: "absolute",
              inset: 0,
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              fontSize: 32,
              fontWeight: 900,
              color: "rgba(255,255,255,0.85)",
              userSelect: "none",
            }}
          >
            {product.brand.slice(0, 2).toUpperCase()}
          </Typography>
        )}
        <Chip
          size="small"
          label={product.category}
          sx={{
            position: "absolute",
            bottom: 8,
            left: 8,
            bgcolor: "rgba(255,255,255,0.85)",
            height: 20,
            "& .MuiChip-label": { px: 1, fontSize: 10, fontWeight: 500, color: "#334155" },
          }}
        />
        {product.boost_until ? (
          <Chip
            size="small"
            color="primary"
            label="Продвижение"
            sx={{
              position: "absolute",
              top: 8,
              left: 8,
              height: 20,
              "& .MuiChip-label": { px: 1, fontSize: 10, fontWeight: 700 },
            }}
          />
        ) : null}
        {product.discount_percent ? (
          <Chip
            size="small"
            color="error"
            label={`−${product.discount_percent}%`}
            sx={{
              position: "absolute",
              top: 8,
              right: 8,
              height: 20,
              "& .MuiChip-label": { px: 1, fontSize: 10, fontWeight: 700 },
            }}
          />
        ) : null}
      </Box>
      <Box sx={{ display: "flex", flex: 1, flexDirection: "column", gap: 0.5, p: 1.5 }}>
        <Typography variant="caption" color="text.secondary">
          {product.brand}
        </Typography>
        <Link
          component={NextLink}
          href={productHref(product.id, product.title)}
          underline="hover"
          sx={{
            display: "-webkit-box",
            WebkitLineClamp: 2,
            WebkitBoxOrient: "vertical",
            overflow: "hidden",
            typography: "body2",
            fontWeight: 500,
            color: "text.primary",
            lineHeight: 1.35,
            minHeight: 36,
          }}
        >
          {product.title}
        </Link>
        <Box sx={{ mt: "auto", pt: 1.5 }}>
          {product.discount_percent ? (
            <Box sx={{ display: "flex", alignItems: "baseline", gap: 1 }}>
              <Typography variant="body1" sx={{ fontWeight: 700, color: "error.main" }}>
                {formatPrice({
                  minor_units: discountedMinor(product.price, product.discount_percent),
                  currency: product.price.currency,
                })}
              </Typography>
              <Typography variant="caption" color="text.secondary" sx={{ textDecoration: "line-through" }}>
                {formatPrice(product.price)}
              </Typography>
            </Box>
          ) : (
            <Typography variant="h6" sx={{ fontWeight: 900 }}>
              {formatPrice(product.price)}
            </Typography>
          )}
        </Box>
        <Box sx={{ display: "flex", alignItems: "center", gap: 1, mt: 0.5 }}>
          <AddToCartButton sku={product.sku} />
          <Button
            variant="outlined"
            size="small"
            href={productHref(product.id, product.title)}
            sx={{ flexShrink: 0, color: "text.secondary", borderColor: "divider" }}
          >
            Подробнее
          </Button>
        </Box>
      </Box>
    </Card>
  );
}

// NOTE: card-level favorite/compare toggles are wired in Phase C1
// (see shared/lib/collections.ts) via a client-side overlay component.
