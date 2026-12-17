import type { NextConfig } from "next";

const apiOrigin = process.env.TRADISENSE_API_URL || "http://127.0.0.1:8000";

const nextConfig: NextConfig = {
  cacheComponents: false,
  async rewrites() {
    return [
      {
        source: "/api/:path*",
        destination: `${apiOrigin}/api/:path*`,
      },
    ];
  },
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
};

export default nextConfig;
