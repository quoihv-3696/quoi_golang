import { NextResponse, type NextRequest } from "next/server";

import { ADMIN_HOME, ADMIN_LOGIN } from "@/lib/admin-paths";

// Cookie đăng nhập do API set (HttpOnly). Proxy chỉ kiểm có cookie hay không để chặn sớm;
// cookie còn hợp lệ hay không do API quyết định qua GET /api/admin/me.
const ADMIN_COOKIE = "admin_token";

const PUBLIC_PATHS = [ADMIN_LOGIN];

export function proxy(request: NextRequest) {
  const { pathname, search } = request.nextUrl;
  if (PUBLIC_PATHS.includes(pathname)) return NextResponse.next();
  if (request.cookies.has(ADMIN_COOKIE)) return NextResponse.next();

  const loginUrl = new URL(ADMIN_LOGIN, request.url);
  if (pathname !== ADMIN_HOME) loginUrl.searchParams.set("next", pathname + search);
  return NextResponse.redirect(loginUrl);
}

export const config = {
  // Chỉ trang quản trị cần đăng nhập; trang công dân ("/" trở đi) và API (Go tự kiểm quyền) không qua đây.
  matcher: ["/admin/:path*"],
};
