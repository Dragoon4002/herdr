import type { NextConfig } from "next";

const MOCKS_ENABLED = process.env.NEXT_PUBLIC_MOCKS === "1";

const nextConfig: NextConfig = {
  output: "export",
  images: { unoptimized: true },
  agentRules: false,
  experimental: { agentUpgrade: false },
  turbopack: {
    root: __dirname,
    resolveAlias: MOCKS_ENABLED ? {} : { "@/lib/mock": "./src/lib/mock-off.ts" },
    rules: {
      "*.css": { loaders: ["@tailwindcss/turbopack"], as: "*.css" },
    },
  },
};

export default nextConfig;
