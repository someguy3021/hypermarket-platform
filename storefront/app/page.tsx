import Link from "next/link";

import { ProductCard } from "@/components/ProductCard";
import { DegradedBanner } from "@/components/DegradedBanner";
import { fetchProducts } from "@/lib/api";

export default async function CatalogPage({
  searchParams,
}: {
  searchParams: Promise<{ cursor?: string }>;
}) {
  const { cursor } = await searchParams;

  let data;
  let failed = false;
  try {
    data = await fetchProducts(cursor);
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
    <div className="space-y-4">
      {data.degraded ? (
        <DegradedBanner>
          Каталог сейчас недоступен — показываем пустую витрину вместо ошибки.
        </DegradedBanner>
      ) : (
        <div className="flex items-baseline justify-between">
          <h1 className="text-xl font-bold">Каталог</h1>
          <p className="text-sm text-slate-400">
            {data.items.length} товаров на странице
          </p>
        </div>
      )}

      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
        {data.items.map((product) => (
          <ProductCard key={product.id} product={product} />
        ))}
      </div>

      {data.next_cursor ? (
        <div className="flex justify-center pt-2">
          <Link
            href={{ query: { cursor: data.next_cursor } }}
            className="rounded-lg border border-[#005bff] px-6 py-2 text-sm font-semibold text-[#005bff] transition hover:bg-[#005bff] hover:text-white"
          >
            Показать ещё
          </Link>
        </div>
      ) : null}
    </div>
  );
}
