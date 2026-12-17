import type { MetadataRoute } from "next";

// Storefront sitemap: static entry points only. Product pages are dynamic
// per-id routes — a full crawl needs the catalog's stable-id export, which
// the gateway does not expose yet (SEO filler, low priority).
const BASE = process.env.NEXT_PUBLIC_SITE_URL ?? "http://localhost:3000";

export default function sitemap(): MetadataRoute.Sitemap {
  return [
    {
      url: BASE,
      changeFrequency: "daily",
      priority: 1,
    },
    {
      url: `${BASE}/search`,
      changeFrequency: "daily",
      priority: 0.9,
    },
  ];
}
