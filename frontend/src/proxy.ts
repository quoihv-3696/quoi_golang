import { NextResponse, type NextRequest } from "next/server";

import { ADMIN_HOME, ADMIN_LOGIN } from "@/lib/admin-paths";

// Access token nằm trong bộ nhớ trình duyệt và cookie refresh bị giới hạn Path=/api/admin/auth nên proxy không thấy cả hai.
// API đặt thêm cookie đánh dấu admin_signed_in=1 (không bí mật, không cấp quyền): proxy chỉ dựa vào nó để chặn sớm việc mở
// /admin khi chưa đăng nhập. Phiên có thật hay không do API quyết định qua GET /api/admin/me.
const ADMIN_SIGNED_IN_MARKER = "admin_signed_in";

const PUBLIC_PATHS = [ADMIN_LOGIN];

export function proxy(request: NextRequest) {
  const { pathname, search } = request.nextUrl;
  if (PUBLIC_PATHS.includes(pathname)) return NextResponse.next();
  if (request.cookies.has(ADMIN_SIGNED_IN_MARKER)) return NextResponse.next();

  const loginUrl = new URL(ADMIN_LOGIN, request.url);
  if (pathname !== ADMIN_HOME) loginUrl.searchParams.set("next", pathname + search);
  return NextResponse.redirect(loginUrl);
}

export const config = {
  // Chỉ trang quản trị cần đăng nhập; trang công dân ("/" trở đi) và API (Go tự kiểm quyền) không qua đây.
  matcher: ["/admin/:path*"],
};
