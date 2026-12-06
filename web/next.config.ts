import type { NextConfig } from "next";

// Prod builds swap the MSW gate for a passthrough so no mock code ships.
const MOCKS_ENABLED = process.env.NEXT_PUBLIC_API_MOCKS === "1";
const IS_DEV = process.env.NODE_ENV !== "production";
// Dev server proxies the API to the running stack's Caddy so the UI hot-reloads against the real backend.
const BACKEND_URL = process.env.HERDR_BACKEND_URL ?? "http://localhost:8000";

const nextConfig: NextConfig = {
  output: IS_DEV ? undefined : "export",
  // gzip in the dev proxy buffers SSE, so live events and ticks never reach the page.
  compress: false,
  ...(IS_DEV && !MOCKS_ENABLED && { rewrites: async () => [{ source: "/api/:path*", destination: `${BACKEND_URL}/api/:path*` }] }),
  images: { unoptimized: true },
  agentRules: false,
  experimental: { agentUpgrade: false },
  turbopack: {
    resolveAlias: MOCKS_ENABLED ? {} : { "@/mocks/browser": "./src/mocks/browser-off.tsx" },
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
};

export default nextConfig;
