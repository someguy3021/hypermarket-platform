import type { MetadataRoute } from "next";

import { fetchProducts } from "@/entities/product";
import { productHref } from "@/shared/lib/slug";

// Storefront sitemap: static entry points + product pages (slug URLs) from
// the first catalog pages — enough for the demo dataset to be crawlable.
const BASE = process.env.NEXT_PUBLIC_SITE_URL ?? "http://localhost:3000";

export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  const entries: MetadataRoute.Sitemap = [
    { url: BASE, changeFrequency: "daily", priority: 1 },
    { url: `${BASE}/search`, changeFrequency: "daily", priority: 0.9 },
  ];

  let cursor: string | undefined;
  for (let page = 0; page < 5; page++) {
    // Sequential cursor pages: each request needs the previous token, so an
    // await per page is the shape of the algorithm.
    // oxlint-disable-next-line no-await-in-loop
    const data = await fetchProducts(cursor).catch(() => null);
    if (!data || data.degraded) {
      break;
    }
    for (const p of data.items) {
      entries.push({
        url: `${BASE}${productHref(p.id, p.title)}`,
        changeFrequency: "weekly",
        priority: 0.8,
      });
    }
    if (!data.next_cursor) {
      break;
    }
    cursor = data.next_cursor;
  }
  return entries;
}
