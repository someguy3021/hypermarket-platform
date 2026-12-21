import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  // Standalone output: the Docker image ships only the pruned server bundle.
  output: "standalone",
  // Feature 14.8 (perf layer M3): negotiate modern image formats per
  // Accept — AVIF first, WebP fallback; sharp does the transcoding.
  images: {
    formats: ["image/avif", "image/webp"],
  },
  // The assistant chat widget calls the gateway with a RELATIVE URL (works
  // identically on localhost and in the compose network), so the storefront
  // proxies the assistant surface. Internal RSC fetches use the absolute
  // GATEWAY_BASE_URL and never touch this path table.
  async rewrites() {
    const gateway = process.env.GATEWAY_BASE_URL ?? "http://localhost:8090";
    return [
      { source: "/api/v1/assistant/:path*", destination: `${gateway}/api/v1/assistant/:path*` },
      // Seller cabinet: relative fetches keep the JWT out of JS-visible URLs.
      { source: "/api/v1/seller/:path*", destination: `${gateway}/api/v1/seller/:path*` },
      // Media files: media/  serves them, but nothing proxied the path before
      // the edge existed — next/image's internal source fetch and plain dev
      // (no edge) both need the storefront to forward /media/* itself. The
      // edge still front-caches this path for browsers (x-cache: HIT).
      { source: "/media/:path*", destination: "http://media:8093/media/:path*" },
    ];
  },
};

export default nextConfig;
