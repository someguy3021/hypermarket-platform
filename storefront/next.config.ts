import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  // Standalone output: the Docker image ships only the pruned server bundle.
  output: "standalone",
};

export default nextConfig;
