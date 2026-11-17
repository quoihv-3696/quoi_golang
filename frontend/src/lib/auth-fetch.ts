import type { Middleware } from "openapi-fetch";

import type { AccessTokenManager } from "@/lib/access-token-manager";
import { PSMS_CLIENT_HEADER } from "@/lib/psms-client-header";

// Gắn Bearer vào mọi lời gọi và tự xử lý 401: refresh (qua cookie HttpOnly) rồi gửi lại ĐÚNG MỘT lần.

// Refresh thất bại vì lỗi tạm (5xx / 429 / mạng): phiên vẫn còn nên không đăng xuất. Lỗi này được ném ra như lỗi mạng để
// người gọi (apiRequest, fetchCurrent*, ...) hiện "Không kết nối được máy chủ"; lần gọi sau sẽ thử refresh lại.
export class AuthUnavailableError extends Error {
  constructor() {
    super("Không kết nối được máy chủ. Vui lòng thử lại.");
  }
}

// Đăng nhập / đăng ký / refresh chạy khi chưa có phiên: không bootstrap, không gắn Bearer.
const ANONYMOUS_PATH = /\/auth\/(login|register|refresh)$/;
const LOGOUT_PATH = /\/auth\/logout$/;

// Trạng thái lúc gửi request, đủ để quyết định cách xử lý 401.
type Sent = {
  token: string | null;
  // Request vừa chờ một lần refresh (bootstrap) của chính nó: 401 không có token nghĩa là KHÔNG có phiên, khỏi refresh lần nữa.
  fresh: boolean;
  // Bootstrap gặp lỗi tạm: 401 nhận được không đủ để kết luận đã đăng xuất.
  unavailable: boolean;
};

async function prepare(manager: AccessTokenManager): Promise<Sent> {
  const before = manager.refreshCount();
  const ready = await manager.ensureReady();
  return { token: manager.getToken(), fresh: manager.refreshCount() !== before, unavailable: ready === "unavailable" };
}

// recover xử lý một phản hồi 401: trả token mới để gửi lại, hoặc null khi đã hết phiên (đã clear()); ném
// AuthUnavailableError khi chưa kết luận được.
async function recover(manager: AccessTokenManager, sent: Sent): Promise<string | null> {
  if (sent.unavailable) throw new AuthUnavailableError();
  const current = manager.getToken();
  // Lời gọi khác (hoặc đăng nhập) đã đổi token từ lúc request này gửi đi: dùng token đó, không xoay refresh token lần nữa.
  if (current && current !== sent.token) return current;
  if (!sent.token && sent.fresh) {
    manager.clear();
    return null;
  }
  const result = await manager.refresh();
  if (result === "unavailable") throw new AuthUnavailableError();
  const token = result === "ok" ? manager.getToken() : null;
  if (!token) manager.clear();
  return token;
}

const bearer = (token: string) => `Bearer ${token}`;

// createAuthMiddleware cho openapi-fetch. Đăng ký SAU các middleware khác của client: onResponse chạy theo thứ tự ngược, nên
// việc refresh + gửi lại diễn ra trước khi middleware khác (vd. phát hiện account_locked) nhìn phản hồi cuối.
export function createAuthMiddleware(manager: AccessTokenManager): Middleware {
  // Gắn thông tin lúc gửi vào chính Request để onResponse tìm lại, kèm bản sao chưa dùng thân để gửi lại (multipart đã bị
  // tiêu thụ sau lần gửi đầu).
  const sent = new WeakMap<Request, Sent & { pristine: Request }>();

  return {
    async onRequest({ request, schemaPath }) {
      if (LOGOUT_PATH.test(schemaPath)) {
        // Logout cần header chống CSRF; không chờ bootstrap (không cần refresh chỉ để đăng xuất), có token thì gắn.
        for (const [name, value] of Object.entries(PSMS_CLIENT_HEADER)) request.headers.set(name, value);
        const token = manager.getToken();
        if (token) request.headers.set("Authorization", bearer(token));
        return;
      }
      if (ANONYMOUS_PATH.test(schemaPath)) return;
      const state = await prepare(manager);
      if (state.token) request.headers.set("Authorization", bearer(state.token));
      sent.set(request, { ...state, pristine: request.clone() });
    },

    async onResponse({ request, response }) {
      const info = sent.get(request);
      if (response.status !== 401 || !info) return;
      sent.delete(request);
      const token = await recover(manager, info);
      if (!token) return; // hết phiên: trả nguyên 401 cho người gọi
      const headers = new Headers(info.pristine.headers);
      headers.set("Authorization", bearer(token));
      const retried = await fetch(new Request(info.pristine, { headers }));
      if (retried.status === 401) manager.clear();
      return retried;
    },
  };
}

// authFetch: fetch thô (tải CSV, xem trước tài liệu) với cùng logic. init.body (nếu có) phải gửi lại được (chuỗi, FormData,
// Blob), không phải stream.
export async function authFetch(manager: AccessTokenManager, url: string, init: RequestInit = {}): Promise<Response> {
  const send = (token: string | null) => {
    const headers = new Headers(init.headers);
    if (token) headers.set("Authorization", bearer(token));
    return fetch(url, { ...init, headers, credentials: "same-origin" });
  };
  const state = await prepare(manager);
  const response = await send(state.token);
  if (response.status !== 401) return response;
  const token = await recover(manager, state);
  if (!token) return response;
  const retried = await send(token);
  if (retried.status === 401) manager.clear();
  return retried;
}
