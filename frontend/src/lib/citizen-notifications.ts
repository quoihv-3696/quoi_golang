import { apiRequest, type ListMeta } from "@/lib/api-client";
import type { components } from "@/lib/api-types";
import { citizenApi } from "@/lib/citizen-session";

// Thông báo của công dân qua API phase 13: danh sách / số chưa đọc, đánh dấu đã đọc, cài đặt nhận email.

export type CitizenNotification = components["schemas"]["dto.NotificationResponse"];
export type NotificationType = NonNullable<CitizenNotification["type"]>;
export type NotificationList = { data: CitizenNotification[]; meta: ListMeta; unreadCount: number };
export type NotificationSettings = { email_enabled: boolean };

// Khóa theo id công dân (người khác đăng nhập cùng tab không thấy dữ liệu cũ); đăng xuất thì xóa cả nhóm.
export const CITIZEN_NOTIFICATIONS_QUERY_PREFIX = ["citizen", "notifications"] as const;
export const notificationsScopeKey = (citizenId: number) => [...CITIZEN_NOTIFICATIONS_QUERY_PREFIX, citizenId] as const;
export const notificationListKey = (citizenId: number, unreadOnly: boolean, page: number, size: number) =>
  [...notificationsScopeKey(citizenId), "list", { unreadOnly, page, size }] as const;
export const notificationListPrefix = (citizenId: number) => [...notificationsScopeKey(citizenId), "list"] as const;
export const unreadCountKey = (citizenId: number) => [...notificationsScopeKey(citizenId), "unread-count"] as const;
export const notificationSettingsKey = (citizenId: number) =>
  [...notificationsScopeKey(citizenId), "settings"] as const;

// Trang / cỡ trang của trang thông báo lấy từ useTableSearchParams (đã chuẩn hóa theo giới hạn của API).
export async function fetchNotifications(params: {
  page: number;
  size: number;
  unreadOnly: boolean;
}): Promise<NotificationList> {
  const { page, size } = params;
  const query = { page, size, ...(params.unreadOnly ? { unread_only: true } : {}) };
  const body = await apiRequest(
    () => citizenApi.GET("/me/notifications", { params: { query } }),
    "Không tải được thông báo.",
  );
  const data = body?.data ?? [];
  return {
    data,
    meta: {
      page: body?.meta?.page ?? page,
      size: body?.meta?.size ?? size,
      total: body?.meta?.total ?? data.length,
    },
    unreadCount: body?.unread_count ?? 0,
  };
}

// Số chưa đọc cho chuông trên header: size nhỏ nhất, chỉ lấy unread_count.
export async function fetchUnreadCount(): Promise<number> {
  return (await fetchNotifications({ page: 1, size: 1, unreadOnly: false })).unreadCount;
}

export async function markNotificationRead(id: number): Promise<void> {
  await apiRequest(
    () => citizenApi.PATCH("/me/notifications/{id}/read", { params: { path: { id } } }),
    "Chưa đánh dấu được thông báo đã đọc.",
  );
}

export async function markAllNotificationsRead(): Promise<void> {
  await apiRequest(() => citizenApi.PATCH("/me/notifications/read-all"), "Chưa đánh dấu được tất cả đã đọc.");
}

export async function fetchNotificationSettings(): Promise<NotificationSettings> {
  const body = await apiRequest(() => citizenApi.GET("/me/notification-settings"), "Không tải được cài đặt thông báo.");
  return { email_enabled: emailEnabledFrom(body, "Không tải được cài đặt thông báo.") };
}

export async function updateNotificationSettings(emailEnabled: boolean): Promise<NotificationSettings> {
  const body = await apiRequest(
    () => citizenApi.PUT("/me/notification-settings", { body: { email_enabled: emailEnabled } }),
    "Chưa lưu được cài đặt thông báo.",
  );
  return { email_enabled: emailEnabledFrom(body, "Chưa lưu được cài đặt thông báo.") };
}

// emailEnabledFrom đọc cờ từ response; thiếu thì báo lỗi thay vì đoán (công tắc hiện sai trạng thái thật).
function emailEnabledFrom(body: { email_enabled?: boolean } | undefined, message: string): boolean {
  if (typeof body?.email_enabled !== "boolean") throw new Error(message);
  return body.email_enabled;
}
