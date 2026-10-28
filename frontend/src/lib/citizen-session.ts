import createClient from "openapi-fetch";

import type { paths } from "@/lib/api-types";

// Phiên đăng nhập công dân — TẠM (phase 06b, chỉ frontend): API công dân chỉ nhận header Bearer nên token được giữ ở
// localStorage. Phase 09 chuyển sang cookie HttpOnly citizen_token do API đặt; khi đó chỉ sửa file này.
const TOKEN_KEY = "citizen_token";
const listeners = new Set<() => void>();

// getCitizenToken trả null khi chưa đăng nhập, khi render phía server hoặc khi trình duyệt chặn localStorage.
export function getCitizenToken(): string | null {
  if (typeof window === "undefined") return null;
  try {
    return window.localStorage.getItem(TOKEN_KEY);
  } catch {
    return null;
  }
}

export function setCitizenToken(token: string) {
  try {
    window.localStorage.setItem(TOKEN_KEY, token);
  } catch {
    // Không lưu được (chế độ riêng tư chặn storage): phiên chỉ còn trong tab tới khi tải lại.
  }
  notify();
}

export function clearCitizenToken() {
  try {
    window.localStorage.removeItem(TOKEN_KEY);
  } catch {
    // Không có gì để xóa.
  }
  notify();
}

function notify() {
  for (const listener of listeners) listener();
}

// subscribeCitizenToken dùng cho useSyncExternalStore: báo khi token đổi trong tab này (set / clear) hoặc ở tab khác
// (sự kiện storage), để mọi tab cùng đăng nhập / đăng xuất.
export function subscribeCitizenToken(listener: () => void): () => void {
  listeners.add(listener);
  const onStorage = (event: StorageEvent) => {
    if (event.key === TOKEN_KEY || event.key === null) listener();
  };
  window.addEventListener("storage", onStorage);
  return () => {
    listeners.delete(listener);
    window.removeEventListener("storage", onStorage);
  };
}

// citizenSessionId là jti của token (phần payload, không phải bí mật): khóa cache thông tin công dân theo từng phiên
// mà không đưa token vào query key.
export function citizenSessionId(token: string): string {
  try {
    const payload = token.split(".")[1].replace(/-/g, "+").replace(/_/g, "/");
    return String(JSON.parse(atob(payload)).jti ?? "");
  } catch {
    return "";
  }
}

// Đăng nhập / đăng ký không gửi token: phiên đang có không liên quan, và 401 của lần đăng nhập sai không được làm mất
// phiên đó (vd. mở /login ở tab khác).
const ANONYMOUS_PATHS = new Set(["/auth/login", "/auth/register"]);

// citizenApi gọi API công dân kèm Bearer. API trả 401 cho request mang đúng token đang lưu (hết hạn, đã thu hồi, đổi mật
// khẩu ở nơi khác) thì xóa token để giao diện về trạng thái khách; 401 muộn của token cũ không xóa phiên mới.
export const citizenApi = createClient<paths>({ baseUrl: "/api" });
citizenApi.use({
  onRequest({ request, schemaPath }) {
    const token = getCitizenToken();
    if (token && !ANONYMOUS_PATHS.has(schemaPath)) request.headers.set("Authorization", `Bearer ${token}`);
    return request;
  },
  onResponse({ request, response }) {
    const token = getCitizenToken();
    if (response.status === 401 && token && request.headers.get("Authorization") === `Bearer ${token}`) {
      clearCitizenToken();
    }
    return response;
  },
});
