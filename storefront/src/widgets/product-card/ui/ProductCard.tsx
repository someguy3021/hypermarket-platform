import Link from "next/link";
import Button from "@mui/material/Button";
import Card from "@mui/material/Card";
import Chip from "@mui/material/Chip";
import type { Product } from "@/entities/product";
import { formatPrice, hueFromString } from "@/shared/lib/money";

function discountedMinor(price: Product["price"], percent: number): number {
  const base = price.minor_units;
  const full = base * percent;
  const discount = Math.floor(full / 100) + (full % 100 >= 50 ? 1 : 0);
  return base - discount;
}
import { AddToCartButton } from "@/features/add-to-cart";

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
        },
        {
          "&:hover": { boxShadow: 4, borderColor: "primary.main" },
        },
      ]}
    >
      <div
        className="relative aspect-square"
        style={{
          background: `linear-gradient(135deg, hsl(${hue} 70% 88%), hsl(${
            (hue + 40) % 360
          } 70% 76%))`,
        }}
      >
        {/* Seeded category artwork; real photos replace it via media/upload. */}
        {product.image_url ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img
            src={product.image_url}
            alt={product.title}
            loading="lazy"
            className="absolute inset-0 h-full w-full object-cover"
          />
        ) : (
          <span className="absolute inset-0 flex select-none items-center justify-center text-3xl font-black text-white/85">
            {product.brand.slice(0, 2).toUpperCase()}
          </span>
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
            "& .MuiChip-label": { px: 1, fontSize: 10, fontWeight: 500 },
          }}
        />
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
      </div>
      <div className="flex flex-1 flex-col gap-1 p-3">
        <p className="text-xs text-slate-400">{product.brand}</p>
        <h2 className="line-clamp-2 text-sm leading-snug">
          <Link
            href={`/product/${product.id}`}
            className="transition hover:text-[#005bff]"
          >
            {product.title}
          </Link>
        </h2>
        <p className="mt-auto pt-2 text-lg font-bold text-slate-900">
          {product.discount_percent ? (
            <>
              <span className="mr-2 text-base text-[#f91155]">
                {formatPrice({
                  minor_units: discountedMinor(product.price, product.discount_percent),
                  currency: product.price.currency,
                })}
              </span>
              <span className="text-sm font-normal text-slate-400 line-through">
                {formatPrice(product.price)}
              </span>
            </>
          ) : (
            formatPrice(product.price)
          )}
        </p>
        <div className="flex items-center gap-2">
          <AddToCartButton sku={product.sku} />
          <Button
            variant="outlined"
            size="small"
            href={`/product/${product.id}`}
            sx={{ flexShrink: 0, color: "text.secondary", borderColor: "divider" }}
          >
            Подробнее
          </Button>
        </div>
      </div>
    </Card>
  );
}
