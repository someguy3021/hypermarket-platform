import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  // Standalone output: the Docker image ships only the pruned server bundle.
  output: "standalone",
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
    ];
  },
};

export default nextConfig;
