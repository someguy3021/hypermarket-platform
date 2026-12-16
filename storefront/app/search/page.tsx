// Search results page (RSC): hybrid search with facet filters over the
// catalog contract (roadmap stage E6). Filters arrive as
// /search?q=…&category_id=…&sort=…&filter.<key>=….

import Link from "next/link";
import type { Metadata } from "next";
import { fetchSearch, fetchCategories, SearchParams, Category } from "@/lib/search";
import { ProductCard } from "@/components/ProductCard";
import { DegradedBanner } from "@/components/DegradedBanner";
import { SearchBox } from "@/components/SearchBox";

type SearchQuery = {
  q?: string;
  category_id?: string;
  sort?: string;
  cursor?: string;
  [key: string]: string | string[] | undefined;
};


export async function generateMetadata({
  searchParams,
}: {
  searchParams: Promise<SearchQuery>;
}): Promise<Metadata> {
  const resolved = await searchParams;
  const q = typeof resolved.q === "string" ? resolved.q : "";
  return {
    title: q ? `«${q}» — поиск — Hypermarket` : "Каталог — Hypermarket",
    robots: { index: Boolean(q || resolved.category_id) },
  };
}

function readFilters(query: SearchQuery): Record<string, string> {
  const filters: Record<string, string> = {};
  for (const [key, value] of Object.entries(query)) {
    if (key.startsWith("filter.") && typeof value === "string" && value !== "") {
      filters[key.slice("filter.".length)] = value;
    }
  }
  return filters;
}

function facetHref(query: SearchQuery, key: string, rawValue: string): string {
  const params = new URLSearchParams();
  if (query.q) {
    params.set("q", query.q);
  }
  if (query.category_id) {
    params.set("category_id", query.category_id);
  }
  if (query.sort) {
    params.set("sort", query.sort);
  }
  // Toggle: clicking an active facet value clears it.
  const filters = readFilters(query);
  for (const [fkey, fval] of Object.entries(filters)) {
    if (fkey !== key || fval !== rawValue) {
      params.set(`filter.${fkey}`, fval);
    }
  }
  if (filters[key] !== rawValue) {
    params.set(`filter.${key}`, rawValue);
  }
  return `/search?${params.toString()}`;
}

function renderTree(categories: Category[], query: SearchQuery): React.ReactNode {
  return categories.map((cat) => {
    const active = query.category_id === cat.id;
    const params = new URLSearchParams();
    if (query.q) {
      params.set("q", query.q);
    }
    if (!active) {
      params.set("category_id", cat.id);
    }
    for (const [key, value] of Object.entries(readFilters(query))) {
      params.set(`filter.${key}`, value);
    }
    return (
      <li key={cat.id}>
        <Link
          href={`/search?${params.toString()}`}
          className={`block rounded px-2 py-1 text-sm transition hover:bg-slate-100 ${
            active ? "bg-[#005bff]/10 font-medium text-[#005bff]" : "text-slate-600"
          }`}
        >
          {cat.title}
        </Link>
        {(cat.children?.length ?? 0) > 0 ? (
          <ul className="ml-3 border-l border-slate-200">{renderTree(cat.children ?? [], query)}</ul>
        ) : null}
      </li>
    );
  });
}

export default async function SearchPage({
  searchParams,
}: {
  searchParams: Promise<SearchQuery>;
}) {
  const query = await searchParams;
  const q = typeof query.q === "string" ? query.q : "";
  const params: SearchParams = {
    q,
    category_id: typeof query.category_id === "string" ? query.category_id : undefined,
    sort: typeof query.sort === "string" ? query.sort : undefined,
    cursor: typeof query.cursor === "string" ? query.cursor : undefined,
    filters: readFilters(query),
    limit: 24,
  };

  const [result, categoriesResp] = await Promise.all([
    fetchSearch(params).catch(() => null),
    fetchCategories().catch(() => null),
  ]);

  return (
    <div className="space-y-4">
      <header className="rounded-xl bg-white p-4 shadow-sm ring-1 ring-slate-100">
        <h1 className="mb-3 text-lg font-bold">
          {q ? `Результаты поиска: «${q}»` : "Каталог"}
        </h1>
        {result ? (
          <p className="text-sm text-slate-500">
            Найдено {result.total} товаров
            {result.next_cursor ? " — есть ещё страницы" : ""}
          </p>
        ) : (
          <DegradedBanner>Каталог сейчас недоступен — попробуйте обновить страницу позже.</DegradedBanner>
        )}
      </header>

      <div className="grid grid-cols-1 gap-4 md:grid-cols-[240px_1fr]">
        <aside className="space-y-4">
          {categoriesResp ? (
            <section className="rounded-xl bg-white p-3 shadow-sm ring-1 ring-slate-100">
              <h2 className="mb-2 px-2 text-xs font-semibold uppercase tracking-wide text-slate-400">
                Категории
              </h2>
              <ul>{renderTree(categoriesResp.categories, query)}</ul>
            </section>
          ) : null}

          {result && (result.facets?.length ?? 0) > 0 ? (
            result.facets.map((facet) => (
              <section
                key={facet.key}
                className="rounded-xl bg-white p-3 shadow-sm ring-1 ring-slate-100"
              >
                <h2 className="mb-2 px-2 text-xs font-semibold uppercase tracking-wide text-slate-400">
                  {facet.title}
                </h2>
                <ul className="space-y-1">
                  {facet.values.map((value) => {
                    const raw = value.value.string ?? String(value.value.number ?? "");
                    const active = params.filters?.[facet.key] === raw;
                    return (
                      <li key={raw}>
                        <Link
                          href={facetHref(query, facet.key, raw)}
                          className={`flex items-center justify-between rounded px-2 py-1 text-sm transition hover:bg-slate-100 ${
                            active ? "bg-[#005bff]/10 font-medium text-[#005bff]" : "text-slate-600"
                          }`}
                        >
                          <span>{value.label}</span>
                          <span className="text-xs text-slate-400">{value.count}</span>
                        </Link>
                      </li>
                    );
                  })}
                </ul>
              </section>
            ))
          ) : null}
        </aside>

        <section>
          {result && (result.items?.length ?? 0) > 0 ? (
            <>
              <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
                {result.items.map((product) => (
                  <ProductCard key={product.id} product={product} />
                ))}
              </div>
              {result.next_cursor ? (
                <div className="mt-4 text-center">
                  <Link
                    href={`/search?${new URLSearchParams({
                      ...(q ? { q } : {}),
                      ...(params.category_id ? { category_id: params.category_id } : {}),
                      ...(params.sort ? { sort: params.sort } : {}),
                      ...Object.fromEntries(
                        Object.entries(params.filters ?? {}).map(([k, v]) => [`filter.${k}`, v]),
                      ),
                      cursor: result.next_cursor,
                    }).toString()}`}
                    className="inline-block rounded-lg bg-white px-5 py-2 text-sm font-medium shadow-sm ring-1 ring-slate-200 transition hover:shadow-md"
                  >
                    Показать ещё
                  </Link>
                </div>
              ) : null}
            </>
          ) : result ? (
            <div className="rounded-xl bg-white p-6 shadow-sm ring-1 ring-slate-100">
              <p className="text-center text-slate-500">
                По запросу ничего не нашлось. Попробуйте изменить запрос или сбросить фильтры.
              </p>
              <p className="mt-3 text-center text-xs uppercase tracking-wide text-slate-400">
                Может, вы искали:
              </p>
              <div className="mt-2 flex flex-wrap justify-center gap-2">
                {(categoriesResp?.categories ?? []).slice(0, 8).map((cat) => (
                  <Link
                    key={cat.id}
                    href={`/search?q=${encodeURIComponent(cat.title)}`}
                    className="rounded-full bg-slate-50 px-3 py-1.5 text-sm text-slate-600 ring-1 ring-slate-200 transition hover:bg-[#005bff]/10 hover:text-[#005bff]"
                  >
                    {cat.title}
                  </Link>
                ))}
              </div>
            </div>
          ) : null}
        </section>
      </div>
    </div>
  );
}
