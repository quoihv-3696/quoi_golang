import createClient from "openapi-fetch";

import { createAccessTokenManager } from "@/lib/access-token-manager";
import { emitAdminLocked } from "@/lib/admin-session";
import type { paths } from "@/lib/api-types";
import { createAuthMiddleware } from "@/lib/auth-fetch";

// Phiên cán bộ: access token trong bộ nhớ tab (gửi bằng Bearer), refresh qua cookie HttpOnly admin_refresh.
export const adminTokens = createAccessTokenManager({ audience: "admin", refreshPath: "/api/admin/auth/refresh" });

// Client gõ kiểu theo Swagger của backend (`make gen-api` sinh api-types.ts).
// Gọi qua /api của chính Next (rewrite sang Go), cùng origin.
export const api = createClient<paths>({ baseUrl: "/api" });

// isAccountLocked: 403 với error.code "account_locked" (tài khoản bị khóa; khác 403 password_change_required).
export async function isAccountLocked(response: Response): Promise<boolean> {
  if (response.status !== 403) return false;
  try {
    return ((await response.clone().json()) as ApiErrorBody).error?.code === "account_locked";
  } catch {
    return false;
  }
}

// Đăng nhập báo khóa bằng chính thông báo của API; đăng xuất không được lặp lại việc đăng xuất.
const LOCK_EXEMPT_PATHS = new Set(["/admin/auth/login", "/admin/auth/logout"]);

// Tài khoản cán bộ đang đăng nhập bị khóa giữa chừng: mọi lời gọi quản trị khác đều trả 403 account_locked.
api.use({
  async onResponse({ schemaPath, response }) {
    if (!schemaPath.startsWith("/admin") || LOCK_EXEMPT_PATHS.has(schemaPath)) return response;
    if (await isAccountLocked(response)) emitAdminLocked();
    return response;
  },
});
// Đăng ký sau middleware khóa tài khoản: onResponse chạy ngược, nên refresh + gửi lại xong mới đến phần kiểm tra 403.
api.use(createAuthMiddleware(adminTokens));

// Phần meta của mọi API danh sách (phase 02): {"data":[...],"meta":{page,size,total}}.
export type ListMeta = { page: number; size: number; total: number };

// Lỗi API theo định dạng chung {"error": {code, message, fields?}} (apperr.Response).
type ApiErrorBody = { error?: { code?: string; message?: string; fields?: Record<string, string> } };

// apiErrorMessage lấy thông báo tiếng Việt API trả về; không có thì dùng fallback.
export function apiErrorMessage(error: unknown, fallback: string): string {
  return (error as ApiErrorBody | undefined)?.error?.message ?? fallback;
}

// apiErrorCode lấy mã lỗi của API (vd. "stale_update", "conflict", "account_locked").
export function apiErrorCode(error: unknown): string | undefined {
  return (error as ApiErrorBody | undefined)?.error?.code;
}

// apiErrorFields lấy lỗi theo từng trường (422 / 409) để gắn vào đúng ô của form.
export function apiErrorFields(error: unknown): Record<string, string> {
  return (error as ApiErrorBody | undefined)?.error?.fields ?? {};
}

// ApiError mang thông báo tiếng Việt, lỗi theo từng ô (422 / 409) và mã HTTP của API (không có khi lỗi mạng), để toast
// hoặc gắn vào form.
export class ApiError extends Error {
  constructor(
    message: string,
    readonly fields: Record<string, string> = {},
    readonly status?: number,
    readonly code?: string,
  ) {
    super(message);
  }
}

// isStaleUpdate: 409 stale_update = khóa lạc quan, bản ghi đã được sửa ở nơi khác sau lúc đọc. Các 409 khác (conflict: vi phạm
// quy tắc nghiệp vụ) không phải do dữ liệu cũ nên không được tải lại / bỏ thay đổi của người dùng.
export function isStaleUpdate(err: unknown): boolean {
  return err instanceof ApiError && err.status === 409 && err.code === "stale_update";
}

// apiRequest gọi API và trả data (undefined với 204); lỗi mạng / lỗi API ném ApiError có thông báo tiếng Việt.
export async function apiRequest<T>(
  call: () => Promise<{ data?: T; error?: unknown; response: Response }>,
  fallback: string,
): Promise<T> {
  let result;
  try {
    result = await call();
  } catch {
    throw new ApiError("Không kết nối được máy chủ. Vui lòng thử lại.");
  }
  if (!result.response.ok) {
    throw new ApiError(
      apiErrorMessage(result.error, fallback),
      apiErrorFields(result.error),
      result.response.status,
      apiErrorCode(result.error),
    );
  }
  return result.data as T;
}
