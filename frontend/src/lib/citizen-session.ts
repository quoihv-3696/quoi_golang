import createClient from "openapi-fetch";

import { isAccountLocked } from "@/lib/api-client";
import type { paths } from "@/lib/api-types";

// Phiên đăng nhập công dân nằm ở cookie HttpOnly citizen_token do API đặt (JS không đọc được, không lưu ở storage).
// Mọi lời gọi đi qua /api cùng origin nên trình duyệt tự gửi cookie.

// "locked": API trả 403 account_locked (tài khoản bị khóa giữa chừng); AccountLockedWatcher đăng xuất rồi phát "signed-out".
export type CitizenSessionEvent = "signed-in" | "signed-out" | "locked";
type Listener = (event: CitizenSessionEvent) => void;

const listeners = new Set<Listener>();

// emitCitizenSession báo cho giao diện (useCurrentCitizen) rằng phiên vừa đổi: đăng nhập thì tải lại /api/me,
// đăng xuất / hết hạn thì về trạng thái khách ngay.
export function emitCitizenSession(event: CitizenSessionEvent) {
  for (const listener of listeners) listener(event);
}

export function subscribeCitizenSession(listener: Listener): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

// Đăng nhập / đăng ký: 401 của lần đăng nhập sai không có nghĩa là phiên đang có đã hết (vd. mở /login ở tab khác).
const ANONYMOUS_PATHS = new Set(["/auth/login", "/auth/register"]);
// Đăng nhập báo khóa bằng thông báo của chính API; đăng xuất không được kích hoạt lại việc đăng xuất.
const LOCK_EXEMPT_PATHS = new Set([...ANONYMOUS_PATHS, "/auth/logout"]);

// citizenApi gọi API công dân bằng cookie. API trả 401 (hết hạn, đã thu hồi, đổi mật khẩu ở nơi khác) thì giao diện
// về trạng thái khách.
export const citizenApi = createClient<paths>({ baseUrl: "/api" });
citizenApi.use({
  async onResponse({ schemaPath, response }) {
    if (response.status === 401 && !ANONYMOUS_PATHS.has(schemaPath)) emitCitizenSession("signed-out");
    else if (!LOCK_EXEMPT_PATHS.has(schemaPath) && (await isAccountLocked(response))) emitCitizenSession("locked");
    return response;
  },
});
