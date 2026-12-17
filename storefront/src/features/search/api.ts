// Storefront search client (server-side fetch in RSC) — the hybrid
// faceted search over GET /api/v1/products?q=…&category_id=…&filter.<k>=….

import { Product } from "@/entities/product";

const GATEWAY_BASE_URL = process.env.GATEWAY_BASE_URL ?? "http://localhost:8090";

export type FacetValue = {
  label: string;
  count: number;
  value: { kind: string; string?: string; number?: number; bool?: boolean };
};

export type Facet = {
  key: string;
  title: string;
  values: FacetValue[];
};

export type SearchResponse = {
  items: Product[];
  total: number;
  facets: Facet[];
  next_cursor?: string;
  degraded: boolean;
};

function buildQueryString(params: SearchParams): string {
  const q = new URLSearchParams();
  if (params.q) {
    q.set("q", params.q);
  }
  if (params.category_id) {
    q.set("category_id", params.category_id);
  }
  if (params.sort) {
    q.set("sort", params.sort);
  }
  if (params.cursor) {
    q.set("cursor", params.cursor);
  }
  q.set("limit", String(params.limit ?? 24));
  for (const [key, value] of Object.entries(params.filters ?? {})) {
    q.set(`filter.${key}`, value);
  }
  return q.toString();
}

export type SearchParams = {
  q?: string;
  category_id?: string;
  sort?: string;
  cursor?: string;
  limit?: number;
  filters?: Record<string, string>;
};

export async function fetchSearch(params: SearchParams): Promise<SearchResponse> {
  const url = new URL("/api/v1/products", GATEWAY_BASE_URL);
  url.search = buildQueryString(params);
  const res = await fetch(url, { next: { revalidate: 15 } });
  if (!res.ok) {
    throw new Error(`gateway responded ${res.status}`);
  }
  return (await res.json()) as SearchResponse;
}

export async function fetchCategories(): Promise<CategoriesResponse> {
  const url = new URL("/api/v1/categories", GATEWAY_BASE_URL);
  const res = await fetch(url, { next: { revalidate: 60 } });
  if (!res.ok) {
    throw new Error(`gateway responded ${res.status}`);
  }
  return (await res.json()) as CategoriesResponse;
}

export type Category = {
  id: string;
  parent_id: string;
  slug: string;
  title: string;
  children: Category[];
};

export type CategoriesResponse = {
  categories: Category[];
};

