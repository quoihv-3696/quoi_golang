import createClient from "openapi-fetch";

import { createAccessTokenManager } from "@/lib/access-token-manager";
import { isAccountLocked } from "@/lib/api-client";
import type { paths } from "@/lib/api-types";
import { createAuthMiddleware } from "@/lib/auth-fetch";

// Phiên công dân: access token trong bộ nhớ tab (gửi bằng Bearer, không lưu ở storage); refresh token là cookie HttpOnly
// citizen_refresh do API đặt. Mọi lời gọi đi qua /api cùng origin.
export const citizenTokens = createAccessTokenManager({ audience: "citizen", refreshPath: "/api/auth/refresh" });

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

// Đang đăng xuất do người dùng bấm (khác 401 do phiên hết hạn): các trang cần đăng nhập đọc cờ này trong lúc nghe
// "signed-out" để chuyển về /login thay vì mở hộp thoại đăng nhập lại. Người nghe được gọi đồng bộ nên cờ chỉ bật trong
// lúc phát sự kiện.
let deliberateSignOut = false;
export const isDeliberateSignOut = () => deliberateSignOut;
export function withDeliberateSignOut(emit: () => void) {
  deliberateSignOut = true;
  try {
    emit();
  } finally {
    deliberateSignOut = false;
  }
}

// Token manager kết thúc phiên (401 không refresh được, đăng xuất, tab khác đăng xuất) -> giao diện về khách. Đăng xuất ở
// tab khác là chủ động: tab này về khách luôn thay vì hỏi đăng nhập lại.
citizenTokens.subscribe((event) => {
  if (event === "remote-signed-out") withDeliberateSignOut(() => emitCitizenSession("signed-out"));
  else emitCitizenSession("signed-out");
});

// Đăng nhập báo khóa bằng thông báo của chính API; đăng xuất không được kích hoạt lại việc đăng xuất.
const LOCK_EXEMPT_PATHS = new Set(["/auth/login", "/auth/register", "/auth/logout"]);

// citizenApi gọi API công dân bằng Bearer. API trả 401 mà refresh không cứu được (hết hạn, đã thu hồi, đổi mật khẩu ở nơi
// khác) thì auth middleware clear() phiên và giao diện về khách (hộp thoại đăng nhập lại).
export const citizenApi = createClient<paths>({ baseUrl: "/api" });
citizenApi.use({
  async onResponse({ schemaPath, response }) {
    if (!LOCK_EXEMPT_PATHS.has(schemaPath) && (await isAccountLocked(response))) emitCitizenSession("locked");
    return response;
  },
});
// Đăng ký sau middleware khóa tài khoản: onResponse chạy ngược, nên refresh + gửi lại xong mới đến phần kiểm tra 403.
citizenApi.use(createAuthMiddleware(citizenTokens));
