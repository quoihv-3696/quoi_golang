import type { NextConfig } from "next";

// Go API mà Next chuyển tiếp /api/* tới. Trình duyệt chỉ thấy một origin nên cookie httpOnly
// của API dùng được mà không cần CORS. Đặt API_ORIGIN=http://localhost:4010 để dùng mock Prism.
// Rewrites được ghi vào bản build lúc `next build` (`next start` dùng lại, đổi origin phải build lại), nên build
// production thiếu API_ORIGIN thì dừng luôn thay vì âm thầm trỏ về localhost. Chỉ `next dev` mới dùng mặc định.
function apiOrigin(): string {
  const origin = process.env.API_ORIGIN?.trim();
  if (origin) return origin;
  // `next typegen` (pnpm typecheck) đọc config ở phase build chỉ để sinh kiểu route, không cần origin thật.
  const typegen = process.argv.includes("typegen");
  if (process.env.NODE_ENV === "production" && !typegen) {
    throw new Error("Thiếu API_ORIGIN: cần đặt khi `next build`, vd. API_ORIGIN=https://api.example.com");
  }
  return "http://localhost:8080";
}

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
    return [{ source: "/api/:path*", destination: `${apiOrigin()}/api/:path*` }];
  },
  async redirects() {
    // Admin UI nằm dưới /admin (ADMIN_HOME trong src/lib/admin-paths.ts); "/" để dành cho trang công dân, chưa có thì
    // tạm chuyển sang admin. Không permanent (307) để trình duyệt không nhớ khi "/" có trang thật.
    return [{ source: "/", destination: "/admin", permanent: false }];
  },
};

export default nextConfig;
