import Link from "next/link";
import type { Product } from "@/lib/api";
import { formatPrice, hueFromString } from "@/lib/money";

function discountedMinor(price: Product["price"], percent: number): number {
  const base = price.minor_units;
  const full = base * percent;
  const discount = Math.floor(full / 100) + (full % 100 >= 50 ? 1 : 0);
  return base - discount;
}
import { AddToCartButton } from "@/components/AddToCartButton";

export function ProductCard({ product }: { product: Product }) {
  const hue = hueFromString(product.sku);
  return (
    <article className="group flex flex-col overflow-hidden rounded-xl bg-white shadow-sm ring-1 ring-slate-100 transition hover:shadow-md">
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
        <span className="absolute bottom-2 left-2 rounded bg-white/85 px-1.5 py-0.5 text-[10px] font-medium text-slate-600">
          {product.category}
        </span>
        {product.discount_percent ? (
          <span className="absolute right-2 top-2 rounded bg-[#f91155] px-1.5 py-0.5 text-[10px] font-bold text-white">
            −{product.discount_percent}%
          </span>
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
          <Link
            href={`/product/${product.id}`}
            className="shrink-0 rounded-lg border border-slate-200 px-3 py-2 text-sm text-slate-600 transition hover:border-[#005bff] hover:text-[#005bff]"
          >
            Подробнее
          </Link>
        </div>
      </div>
    </article>
  );
}
