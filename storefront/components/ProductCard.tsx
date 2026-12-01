import type { Product } from "@/lib/api";
import { formatPrice, hueFromString } from "@/lib/money";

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
        {/* Real imagery arrives with the media/upload service. */}
        <span className="absolute inset-0 flex select-none items-center justify-center text-3xl font-black text-white/85">
          {product.brand.slice(0, 2).toUpperCase()}
        </span>
        <span className="absolute bottom-2 left-2 rounded bg-white/85 px-1.5 py-0.5 text-[10px] font-medium text-slate-600">
          {product.category}
        </span>
      </div>
      <div className="flex flex-1 flex-col gap-1 p-3">
        <p className="text-xs text-slate-400">{product.brand}</p>
        <h2 className="line-clamp-2 text-sm leading-snug">{product.title}</h2>
        <p className="mt-auto pt-2 text-lg font-bold text-slate-900">
          {formatPrice(product.price)}
        </p>
        <button
          disabled
          className="mt-2 w-full cursor-not-allowed rounded-lg bg-[#005bff] py-2 text-sm font-semibold text-white opacity-40"
        >
          В корзину
        </button>
      </div>
    </article>
  );
}
