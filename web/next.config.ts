import type { NextConfig } from "next";

// Prod builds swap the MSW gate for a passthrough so no mock code ships.
const MOCKS_ENABLED = process.env.NEXT_PUBLIC_API_MOCKS === "1";

const nextConfig: NextConfig = {
  output: "export",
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
