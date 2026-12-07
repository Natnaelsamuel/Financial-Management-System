import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  agentRules: false,
  output: "standalone",
  poweredByHeader: false,
  async rewrites() {
    const origin = new URL(
      process.env.API_PROXY_TARGET ?? "http://127.0.0.1:8080",
    ).origin;
    return [{ source: "/api/:path*", destination: `${origin}/api/:path*` }];
  },
};

export default nextConfig;
