import type { NextConfig } from "next";

// NEXT_PUBLIC_API_URL ends in /api/v1, which the rewrites below add themselves.
const backendUrl = (
  process.env.BACKEND_URL ||
  process.env.NEXT_PUBLIC_API_URL ||
  "http://localhost:8080"
).replace(/\/api\/v1\/?$/, "");

const nextConfig: NextConfig = {
  reactStrictMode: true,
  async rewrites() {
    return [
      {
        source: "/api/v1/:path*",
        destination: `${backendUrl}/api/v1/:path*`,
      },
      {
        source: "/status",
        destination: `${backendUrl}/status`,
      },
    ];
  },
};

export default nextConfig;
