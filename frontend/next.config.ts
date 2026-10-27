import type { NextConfig } from "next";

// Go API mà Next chuyển tiếp /api/* tới. Trình duyệt chỉ thấy một origin nên cookie httpOnly
// của API dùng được mà không cần CORS. Đặt API_ORIGIN=http://localhost:4010 để dùng mock Prism.
const apiOrigin = process.env.API_ORIGIN ?? "http://localhost:8080";

const nextConfig: NextConfig = {
  cacheComponents: true,
  partialPrefetching: true,
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
  async rewrites() {
    return [{ source: "/api/:path*", destination: `${apiOrigin}/api/:path*` }];
  },
};

export default nextConfig;
