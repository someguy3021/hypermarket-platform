// Gateway REST client (server-side fetch in RSC).

import type { Money } from "@/shared/lib/money";
import { productIdFromParam } from "@/shared/lib/slug";

const GATEWAY_BASE_URL = process.env.GATEWAY_BASE_URL ?? "http://localhost:8080";

export type ProductAttribute = { key: string; title: string; display: string };

export type Product = {
  id: string;
  sku: string;
  title: string;
  description: string;
  brand: string;
  category: string;
  price: Money;
  image_url: string;
  discount_percent?: number;
  // Paid promotion horizon (S7, RFC 3339) — absent when not boosted.
  boost_until?: string;
  attributes?: ProductAttribute[];
};

export type ListResponse = {
  items: Product[];
  next_cursor?: string;
  degraded: boolean;
};

export async function fetchProducts(
  cursor?: string,
  opts?: { boostFirst?: boolean },
): Promise<ListResponse> {
  const url = new URL("/api/v1/products", GATEWAY_BASE_URL);
  url.searchParams.set("limit", "24");
  if (cursor) {
    url.searchParams.set("cursor", cursor);
  }
  // The home feed leads with promoted cards (S7 paid promotion).
  if (opts?.boostFirst) {
    url.searchParams.set("boost_first", "1");
  }
  const res = await fetch(url, { next: { revalidate: 15 } });
  if (!res.ok) {
    throw new Error(`gateway responded ${res.status}`);
  }
  return (await res.json()) as ListResponse;
}

// fetchProduct loads one product card; null when the gateway is unreachable
// (callers render their degraded fallback) and undefined when the product
// genuinely does not exist (callers render 404).
// fetchProductByParam resolves "/product/<slug>-<uuid>" style params: the
// uuid rides in the tail of the param (bare uuids keep working).
export async function fetchProductByParam(
  param: string,
): Promise<Product | null | undefined> {
  return fetchProduct(productIdFromParam(param));
}

export async function fetchProduct(
  id: string,
): Promise<Product | null | undefined> {
  const res = await fetch(`${GATEWAY_BASE_URL}/api/v1/products/${id}`, {
    next: { revalidate: 15 },
  });
  if (res.status === 404) {
    return undefined;
  }
  if (!res.ok) {
    return null;
  }
  return (await res.json()) as Product;
}

// fetchSimilar loads the "similar products" block (nearest neighbours by
// embedding distance, served by the gateway). Degrades to an empty list —
// the card page renders the section only when there is something to show.
export async function fetchSimilar(id: string): Promise<Product[]> {
  const url = new URL(`${GATEWAY_BASE_URL}/api/v1/products/${id}/similar`);
  const res = await fetch(url, { next: { revalidate: 60 } });
  if (!res.ok) {
    return [];
  }
  return (await res.json()) as Product[];
}

// fetchOrderedWith loads the "often ordered with" block: SKUs co-ordered
// with this one, enriched to full cards by the gateway. Degrades to empty.
export async function fetchOrderedWith(sku: string): Promise<Product[]> {
  const res = await fetch(
    `${GATEWAY_BASE_URL}/api/v1/products/${encodeURIComponent(sku)}/ordered-with`,
    { next: { revalidate: 60 } },
  );
  if (!res.ok) {
    return [];
  }
  return (await res.json()) as Product[];
}
