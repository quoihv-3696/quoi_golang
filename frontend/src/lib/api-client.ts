import createClient from "openapi-fetch";

import type { paths } from "@/lib/api-types";

// Client gõ kiểu theo Swagger của backend (`make gen-api` sinh api-types.ts).
// Gọi qua /api của chính Next (rewrite sang Go) nên cookie đăng nhập đi kèm mọi request.
export const api = createClient<paths>({ baseUrl: "/api", credentials: "include" });

// Phần meta của mọi API danh sách (phase 02): {"data":[...],"meta":{page,size,total}}.
export type ListMeta = { page: number; size: number; total: number };

// Lỗi API theo định dạng chung {"error": {code, message, fields?}} (apperr.Response).
type ApiErrorBody = { error?: { code?: string; message?: string; fields?: Record<string, string> } };

// apiErrorMessage lấy thông báo tiếng Việt API trả về; không có thì dùng fallback.
export function apiErrorMessage(error: unknown, fallback: string): string {
  return (error as ApiErrorBody | undefined)?.error?.message ?? fallback;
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
  ) {
    super(message);
  }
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
    throw new ApiError(apiErrorMessage(result.error, fallback), apiErrorFields(result.error), result.response.status);
  }
  return result.data as T;
}
