// Reviews client (server-side fetch in RSC). Reviews attach to SKUs —
// the product card page knows the SKU and renders rating + list + form.

const GATEWAY_BASE_URL = process.env.GATEWAY_BASE_URL ?? "http://localhost:8080";

export type Review = {
  id: string;
  sku: string;
  author: string;
  rating: number;
  text: string;
  created_at: string;
  verified_buyer?: boolean;
  helpful_count?: number;
  reply_text?: string;
  replied_at?: string;
};

export type ProductRating = { average: number; count: number };

export async function fetchProductReviews(
  sku: string,
): Promise<{ reviews: Review[]; next_cursor?: string } | null> {
  const url = new URL(`${GATEWAY_BASE_URL}/api/v1/reviews`);
  url.searchParams.set("sku", sku);
  const res = await fetch(url, { cache: "no-store" });
  if (!res.ok) {
    return null;
  }
  return (await res.json()) as { reviews: Review[]; next_cursor?: string };
}

export async function fetchProductRating(
  sku: string,
): Promise<ProductRating | null> {
  const url = new URL(`${GATEWAY_BASE_URL}/api/v1/rating`);
  url.searchParams.set("sku", sku);
  const res = await fetch(url, { cache: "no-store" });
  if (!res.ok) {
    return null;
  }
  return (await res.json()) as ProductRating;
}

/** Stars line for an aggregate: "★★★★☆ 4.2 (13)" — floor to whole stars. */
export function ratingStars(average: number): string {
  const full = Math.floor(average);
  return "★".repeat(full) + "☆".repeat(5 - full);
}
