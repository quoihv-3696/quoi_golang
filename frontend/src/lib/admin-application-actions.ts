import { useQuery } from "@tanstack/react-query";

import { api, apiRequest } from "@/lib/api-client";
import type { AdminApplicationDetail } from "@/lib/admin-applications";
import type { components } from "@/lib/api-types";

// Thao tác của cán bộ trên hồ sơ (phase 16). Mọi POST trả chi tiết hồ sơ mới (kèm allowed_actions).

export type ApplicationAction = NonNullable<AdminApplicationDetail["allowed_actions"]>[number];
export type ForwardRecipient = components["schemas"]["dto.ForwardRecipient"];

export const NOTE_MAX = 2000;
// Đếm như server: trên chuỗi đã trim (thứ được gửi đi), theo ký tự Unicode (rune) — emoji / chữ ngoài BMP tính 1,
// không phải 2 đơn vị UTF-16.
export const runeCount = (text: string) => [...text.trim()].length;

export const FORWARD_RECIPIENTS_QUERY_KEY = ["admin", "application-forward-recipients"] as const;

export async function fetchForwardRecipients(): Promise<ForwardRecipient[]> {
  const data = await apiRequest(
    () => api.GET("/admin/applications/forward-recipients"),
    "Không tải được danh sách người nhận.",
  );
  return data.data ?? [];
}

// Chỉ tải khi dialog chuyển hồ sơ mở (enabled); người nhận hiếm đổi nên cache ngắn là đủ.
export function useForwardRecipients(enabled: boolean) {
  return useQuery({
    queryKey: FORWARD_RECIPIENTS_QUERY_KEY,
    queryFn: fetchForwardRecipients,
    enabled,
    staleTime: 60_000,
  });
}

export function forwardApplication(id: number, toStaffAccountId: number, message: string) {
  return apiRequest(
    () =>
      api.POST("/admin/applications/{id}/forward", {
        params: { path: { id } },
        body: { to_staff_account_id: toStaffAccountId, message: message.trim() || undefined },
      }),
    "Chưa chuyển được hồ sơ, vui lòng thử lại.",
  );
}

export function requestSupplement(id: number, note: string) {
  return apiRequest(
    () =>
      api.POST("/admin/applications/{id}/request-supplement", {
        params: { path: { id } },
        body: { note: note.trim() },
      }),
    "Chưa yêu cầu được bổ sung, vui lòng thử lại.",
  );
}

export function rejectApplication(id: number, reason: string) {
  return apiRequest(
    () => api.POST("/admin/applications/{id}/reject", { params: { path: { id } }, body: { reason: reason.trim() } }),
    "Chưa từ chối được hồ sơ, vui lòng thử lại.",
  );
}

export function approveApplication(id: number, note: string) {
  return apiRequest(
    () =>
      api.POST("/admin/applications/{id}/approve", {
        params: { path: { id } },
        body: { note: note.trim() || undefined },
      }),
    "Chưa duyệt được hồ sơ, vui lòng thử lại.",
  );
}

export function returnApplicationResult(id: number, note: string) {
  return apiRequest(
    () =>
      api.POST("/admin/applications/{id}/return-result", {
        params: { path: { id } },
        body: { note: note.trim() || undefined },
      }),
    "Chưa trả được kết quả, vui lòng thử lại.",
  );
}

// Tài liệu phản hồi (multipart): note tùy chọn + các phần file_1..file_N.
export function uploadResponseDocuments(id: number, files: File[], note: string) {
  const body = new FormData();
  if (note.trim()) body.append("note", note.trim());
  files.forEach((file, i) => body.append(`file_${i + 1}`, file));
  return apiRequest(
    () =>
      api.POST("/admin/applications/{id}/documents", {
        params: { path: { id } },
        body: { file_1: "" },
        // bodySerializer trả nguyên FormData: trình duyệt tự đặt Content-Type kèm boundary.
        bodySerializer: () => body,
      }),
    "Chưa tải được tài liệu, vui lòng thử lại.",
  );
}
