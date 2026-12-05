import type { NextConfig } from 'next'

const api = (process.env.API_URL ?? 'http://localhost:8080').replace(/\/$/, '')
const relayer = (process.env.RELAYER_URL ?? 'http://localhost:8082').replace(/\/$/, '')

const nextConfig: NextConfig = {
  reactCompiler: true,
  turbopack: {
    rules: {
      '*.css': { loaders: ['@tailwindcss/turbopack'], as: '*.css' },
    },
  },
  // same-origin proxy → no CORS on services
  rewrites: async () => [
    { source: '/api/:path*', destination: `${api}/:path*` },
    { source: '/relayer/:path*', destination: `${relayer}/:path*` },
  ],
}

export default nextConfig
