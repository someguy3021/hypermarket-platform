// Gateway REST client (server-side fetch in RSC).

const GATEWAY_BASE_URL = process.env.GATEWAY_BASE_URL ?? "http://localhost:8080";

export type Money = { minor_units: number; currency: string };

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
};

export type ListResponse = {
  items: Product[];
  next_cursor?: string;
  degraded: boolean;
};

export async function fetchProducts(cursor?: string): Promise<ListResponse> {
  const url = new URL("/api/v1/products", GATEWAY_BASE_URL);
  url.searchParams.set("limit", "24");
  if (cursor) {
    url.searchParams.set("cursor", cursor);
  }
  const res = await fetch(url, { next: { revalidate: 15 } });
  if (!res.ok) {
    throw new Error(`gateway responded ${res.status}`);
  }
  return (await res.json()) as ListResponse;
}
