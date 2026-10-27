import { NextResponse, type NextRequest } from "next/server";

import { devRole } from "@/lib/dev-session";

// Cookie đăng nhập do API set (HttpOnly). Proxy chỉ kiểm có cookie hay không để chặn sớm;
// cookie còn hợp lệ hay không do API quyết định qua GET /api/admin/me.
const ADMIN_COOKIE = "admin_token";

const PUBLIC_PATHS = ["/login"];

export function proxy(request: NextRequest) {
  const { pathname, search } = request.nextUrl;
  if (PUBLIC_PATHS.includes(pathname) || devRole()) return NextResponse.next();
  if (request.cookies.has(ADMIN_COOKIE)) return NextResponse.next();

  const loginUrl = new URL("/login", request.url);
  if (pathname !== "/") loginUrl.searchParams.set("next", pathname + search);
  return NextResponse.redirect(loginUrl);
}

export const config = {
  // Bỏ qua API (Go tự kiểm quyền), tài nguyên của Next và file tĩnh.
  matcher: ["/((?!api|_next/static|_next/image|favicon.ico|.*\\..*).*)"],
};
