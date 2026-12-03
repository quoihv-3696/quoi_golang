import { api, apiRequest, type ListMeta } from "@/lib/api-client";
import type { components, paths } from "@/lib/api-types";

export type ActivityLog = components["schemas"]["dto.ActivityLogResponse"];
export type ActivityAction = { code: string; label: string };
type ListQuery = NonNullable<paths["/admin/activity-logs"]["get"]["parameters"]["query"]>;

export const ACTIVITY_LOGS_QUERY_KEY = ["admin", "activity-logs"] as const;

// Khớp services.ActivityLogRetentionDays: chỉ xóa được nhật ký cũ hơn số ngày này.
export const ACTIVITY_LOG_RETENTION_DAYS = 30;

// Backend hiểu ngày lọc / xóa theo giờ Việt Nam (UTC+7, không đổi giờ theo mùa); UI tính ngày cùng múi giờ đó.
const VIETNAM_TIME_ZONE = "Asia/Ho_Chi_Minh";
const DAY_MS = 86_400_000;

const dateTimeFormat = new Intl.DateTimeFormat("vi-VN", {
  timeZone: VIETNAM_TIME_ZONE,
  dateStyle: "short",
  timeStyle: "medium",
});

const vietnamDayFormat = new Intl.DateTimeFormat("en-CA", { timeZone: VIETNAM_TIME_ZONE });

// vietnamDate là ngày YYYY-MM-DD theo giờ Việt Nam, lệch offsetDays ngày so với hôm nay.
export function vietnamDate(offsetDays = 0): string {
  return vietnamDayFormat.format(Date.now() + offsetDays * DAY_MS);
}

// vietnamDayOf là ngày YYYY-MM-DD theo giờ Việt Nam của một thời điểm ISO.
export function vietnamDayOf(iso: string): string {
  return vietnamDayFormat.format(new Date(iso));
}

// dd/MM/yyyy HH:mm theo giờ Việt Nam (không có giây), vd. ngày nộp hồ sơ.
const dateTimeMinuteFormat = new Intl.DateTimeFormat("en-GB", {
  timeZone: VIETNAM_TIME_ZONE,
  day: "2-digit",
  month: "2-digit",
  year: "numeric",
  hour: "2-digit",
  minute: "2-digit",
  hour12: false,
});

export function formatDateTime(iso: string | undefined): string {
  return iso ? dateTimeFormat.format(new Date(iso)) : "";
}

export function formatDateTimeMinute(iso: string | undefined): string {
  return iso ? dateTimeMinuteFormat.format(new Date(iso)).replace(",", "") : "";
}

// formatDate đổi YYYY-MM-DD sang dd/mm/yyyy để hiển thị.
export function formatDate(date: string): string {
  const [y, m, d] = date.split("-");
  return `${d}/${m}/${y}`;
}

// fetchActivityLogs gửi nguyên bộ lọc trên URL sang API; API kiểm từng tham số (422 nếu sai).
export async function fetchActivityLogs(
  params: Record<string, string>,
): Promise<{ rows: ActivityLog[]; meta: ListMeta }> {
  const query: ListQuery = {
    page: Number(params.page),
    size: Number(params.size),
    action: params.action || undefined,
    actor_type: (params.actor_type || undefined) as ListQuery["actor_type"],
    q: params.q || undefined,
    from: params.from || undefined,
    to: params.to || undefined,
  };
  const data = await apiRequest(
    () => api.GET("/admin/activity-logs", { params: { query } }),
    "Không tải được nhật ký hoạt động.",
  );
  return {
    rows: data.data ?? [],
    meta: {
      page: data.meta?.page ?? query.page ?? 1,
      size: data.meta?.size ?? query.size ?? 20,
      total: data.meta?.total ?? 0,
    },
  };
}

export async function fetchActivityActions(): Promise<ActivityAction[]> {
  const data = await apiRequest(() => api.GET("/admin/activity-logs/actions"), "Không tải được danh mục hành động.");
  return (data.data ?? []).map((a) => ({ code: a.code ?? "", label: a.label ?? a.code ?? "" }));
}

// purgeActivityLogs xóa nhật ký trước ngày before (YYYY-MM-DD) và trả số dòng đã xóa.
export async function purgeActivityLogs(before: string): Promise<number> {
  const data = await apiRequest(
    () => api.DELETE("/admin/activity-logs", { params: { query: { before } } }),
    "Chưa xóa được nhật ký, vui lòng thử lại.",
  );
  return data.deleted ?? 0;
}
