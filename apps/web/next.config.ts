import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  output: "standalone",
  cacheComponents: true,
  partialPrefetching: true,
  async rewrites() {
    return [
      { source: "/agent/:path*", destination: `${process.env.API_INTERNAL_URL ?? "http://127.0.0.1:8081"}/agent/:path*` },
      { source: "/d/:path*", destination: `${process.env.API_INTERNAL_URL ?? "http://127.0.0.1:8081"}/d/:path*` },
      { source: "/api/:path*", destination: `${process.env.API_INTERNAL_URL ?? "http://127.0.0.1:8081"}/api/:path*` },
      { source: "/mcp", destination: `${process.env.API_INTERNAL_URL ?? "http://127.0.0.1:8081"}/mcp` },
      { source: "/oauth/:path*", destination: `${process.env.API_INTERNAL_URL ?? "http://127.0.0.1:8081"}/oauth/:path*` },
      { source: "/.well-known/:path*", destination: `${process.env.API_INTERNAL_URL ?? "http://127.0.0.1:8081"}/.well-known/:path*` },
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
