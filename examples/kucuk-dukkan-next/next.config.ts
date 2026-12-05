import type { NextConfig } from 'next';

const nextConfig: NextConfig = {
  // Kaynak haritaları F0.6 denemesi için açık; üretim derlemesinde de dosya:satır bulunabilsin.
  productionBrowserSourceMaps: true,
  // Next 16 writes an AGENTS.md into the app on dev start; the example keeps its folder clean.
  agentRules: false,
  // The mobile example's web build (Expo, port 8081) calls this API from another origin; the
  // phone itself sends no Origin. traceparent links the phone's step to this server's trace.
  async headers() {
    return [
      {
        source: '/api/:path*',
        headers: [
          { key: 'Access-Control-Allow-Origin', value: 'http://localhost:8081' },
          { key: 'Access-Control-Allow-Methods', value: 'GET, POST, OPTIONS' },
          { key: 'Access-Control-Allow-Headers', value: 'content-type, traceparent' },
        ],
      },
    ];
  },
};

export default nextConfig;
