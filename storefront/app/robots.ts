import type { MetadataRoute } from "next";

const BASE = process.env.NEXT_PUBLIC_SITE_URL ?? "http://localhost:3000";

export default function robots(): MetadataRoute.Robots {
  return {
    rules: [
      {
        userAgent: "*",
        allow: "/",
        // Session-scoped surfaces: no crawl value, no stable content.
        disallow: ["/admin", "/cart", "/orders/", "/login"],
      },
    ],
    sitemap: `${BASE}/sitemap.xml`,
  };
}
