// Search results page (RSC): hybrid search with facet filters over the
// catalog contract (roadmap stage E6). Filters arrive as
// /search?q=…&category_id=…&sort=…&filter.<key>=….

import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Chip from "@mui/material/Chip";
import List from "@mui/material/List";
import ListItemButton from "@mui/material/ListItemButton";
import ListItemText from "@mui/material/ListItemText";
import Paper from "@mui/material/Paper";
import Typography from "@mui/material/Typography";
import NextLink from "next/link";
import type { Metadata } from "next";
import { fetchSearch, fetchCategories, SearchParams, Category } from "@/features/search";
import { ProductCard } from "@/widgets/product-card";
import { DegradedBanner } from "@/shared/ui";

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

const SORTS: { value: string; label: string }[] = [
  { value: "", label: "По релевантности" },
  { value: "price_asc", label: "Сначала дешевле" },
  { value: "price_desc", label: "Сначала дороже" },
  { value: "newest", label: "Новинки" },
];

function sortHref(query: SearchQuery, sort: string): string {
  const params = new URLSearchParams();
  if (query.q) {
    params.set("q", query.q);
  }
  if (query.category_id) {
    params.set("category_id", query.category_id);
  }
  if (sort) {
    params.set("sort", sort);
  }
  for (const [key, value] of Object.entries(readFilters(query))) {
    params.set(`filter.${key}`, value);
  }
  const qs = params.toString();
  return qs ? `/search?${qs}` : "/search";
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
      <ListItemButton
        key={cat.id}
        component={NextLink}
        href={`/search?${params.toString()}`}
        dense
        sx={{
          borderRadius: 2,
          pl: cat.children?.length ? 1 : 2,
          bgcolor: active ? "action.selected" : "transparent",
          color: active ? "primary.main" : "text.primary",
        }}
      >
        <ListItemText
          primary={cat.title}
          slotProps={{ primary: { variant: "body2", sx: { fontWeight: active ? 600 : 400 } } }}
        />
      </ListItemButton>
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
    <Box sx={{ display: "flex", flexDirection: "column", gap: 3 }}>
      <Paper sx={{ p: 2.5, borderRadius: 3 }}>
        <Typography variant="h6" component="h1" sx={{ fontWeight: 700, mb: 1 }}>
          {q ? `Результаты поиска: «${q}»` : "Каталог"}
        </Typography>
        {result ? (
          <Typography variant="body2" color="text.secondary">
            Найдено {result.total} товаров
            {result.next_cursor ? " — есть ещё страницы" : ""}
          </Typography>
        ) : (
          <DegradedBanner>Каталог сейчас недоступен — попробуйте обновить страницу позже.</DegradedBanner>
        )}
        <Box sx={{ display: "flex", flexWrap: "wrap", gap: 1, mt: 1.5 }}>
          {SORTS.map((s) => {
            const active = (query.sort ?? "") === s.value;
            return (
              <Chip
                key={s.value || "default"}
                component={NextLink}
                href={sortHref(query, s.value)}
                label={s.label}
                size="small"
                color={active ? "primary" : "default"}
                variant={active ? "filled" : "outlined"}
                clickable
              />
            );
          })}
        </Box>
      </Paper>

      <Box sx={{ display: "grid", gridTemplateColumns: { xs: "1fr", md: "240px 1fr" }, gap: 3 }}>
        <Box component="aside" sx={{ display: "flex", flexDirection: "column", gap: 2 }}>
          {categoriesResp ? (
            <Paper sx={{ p: 1.5, borderRadius: 3 }}>
              <Typography
                variant="caption"
                sx={{ px: 1, fontWeight: 700, textTransform: "uppercase", letterSpacing: 1, color: "text.secondary" }}
              >
                Категории
              </Typography>
              <List dense disablePadding>
                {renderTree(categoriesResp.categories, query)}
              </List>
            </Paper>
          ) : null}

          {result && (result.facets?.length ?? 0) > 0 ? (
            result.facets.map((facet) => (
              <Paper key={facet.key} sx={{ p: 1.5, borderRadius: 3 }}>
                <Typography
                  variant="caption"
                  sx={{ px: 1, fontWeight: 700, textTransform: "uppercase", letterSpacing: 1, color: "text.secondary" }}
                >
                  {facet.title}
                </Typography>
                <List dense disablePadding>
                  {facet.values.map((value) => {
                    const raw = value.value.string ?? String(value.value.number ?? "");
                    const active = params.filters?.[facet.key] === raw;
                    return (
                      <ListItemButton
                        key={raw}
                        component={NextLink}
                        href={facetHref(query, facet.key, raw)}
                        dense
                        sx={{
                          borderRadius: 2,
                          color: active ? "primary.main" : "text.primary",
                          bgcolor: active ? "action.selected" : "transparent",
                        }}
                      >
                        <ListItemText primary={value.label} slotProps={{ primary: { variant: "body2" } }} />
                        <Typography variant="caption" color="text.secondary">
                          {value.count}
                        </Typography>
                      </ListItemButton>
                    );
                  })}
                </List>
              </Paper>
            ))
          ) : null}
        </Box>

        <Box component="section">
          {result && (result.items?.length ?? 0) > 0 ? (
            <>
              <Box
                sx={{
                  display: "grid",
                  gridTemplateColumns: { xs: "1fr 1fr", sm: "repeat(3, 1fr)", lg: "repeat(4, 1fr)" },
                  gap: 2,
                }}
              >
                {result.items.map((product) => (
                  <ProductCard key={product.id} product={product} />
                ))}
              </Box>
              {result.next_cursor ? (
                <Box sx={{ mt: 3, textAlign: "center" }}>
                  <Button
                    component={NextLink}
                    href={`/search?${new URLSearchParams({
                      ...(q ? { q } : {}),
                      ...(params.category_id ? { category_id: params.category_id } : {}),
                      ...(params.sort ? { sort: params.sort } : {}),
                      ...Object.fromEntries(
                        Object.entries(params.filters ?? {}).map(([k, v]) => [`filter.${k}`, v]),
                      ),
                      cursor: result.next_cursor,
                    }).toString()}`}
                    variant="outlined"
                    size="large"
                    sx={{ px: 6 }}
                  >
                    Показать ещё
                  </Button>
                </Box>
              ) : null}
            </>
          ) : result ? (
            <Paper sx={{ p: 4, borderRadius: 3, textAlign: "center" }}>
              <Typography variant="body1" color="text.secondary">
                По запросу ничего не нашлось. Попробуйте изменить запрос или сбросить фильтры.
              </Typography>
              <Typography
                variant="caption"
                sx={{ mt: 3, display: "block", textTransform: "uppercase", letterSpacing: 1, color: "text.secondary" }}
              >
                Может, вы искали:
              </Typography>
              <Box sx={{ mt: 1.5, display: "flex", flexWrap: "wrap", justifyContent: "center", gap: 1 }}>
                {(categoriesResp?.categories ?? []).slice(0, 8).map((cat) => (
                  <Chip
                    key={cat.id}
                    component={NextLink}
                    href={`/search?q=${encodeURIComponent(cat.title)}`}
                    label={cat.title}
                    variant="outlined"
                    clickable
                  />
                ))}
              </Box>
            </Paper>
          ) : null}
        </Box>
      </Box>
    </Box>
  );
}
