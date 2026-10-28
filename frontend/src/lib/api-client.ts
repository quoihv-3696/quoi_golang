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

