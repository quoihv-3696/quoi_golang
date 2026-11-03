"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";

import {
  markAllNotificationsRead,
  markNotificationRead,
  type NotificationList,
  notificationListPrefix,
  unreadCountKey,
} from "@/lib/citizen-notifications";

// useNotificationRead gom việc đánh dấu đã đọc của trang thông báo. Đánh dấu một thông báo cập nhật ngay cả danh sách
// lẫn số trên chuông. Thành công thì danh sách đang hiện giữ như đã cập nhật (dòng vừa đọc không biến khỏi bộ lọc
// "Chưa đọc" ngay dưới con trỏ / focus bàn phím): các danh sách chỉ bị đánh dấu cũ (refetchType "none"), lần mở lại
// trang / bộ lọc hoặc khi tab lấy lại focus mới tải; số chưa đọc thì hỏi lại ngay. Lỗi thì trả lại như cũ rồi tải lại
// cả danh sách lẫn số chưa đọc từ API. Đánh dấu tất cả xong hay lỗi đều tải lại cả hai.
export function useNotificationRead(citizenId: number) {
  const queryClient = useQueryClient();
  const refresh = () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: notificationListPrefix(citizenId) }),
      queryClient.invalidateQueries({ queryKey: unreadCountKey(citizenId) }),
    ]);

  const markRead = useMutation({
    mutationFn: markNotificationRead,
    onMutate: async (id) => {
      const prefix = notificationListPrefix(citizenId);
      const countKey = unreadCountKey(citizenId);
      await Promise.all([
        queryClient.cancelQueries({ queryKey: prefix }),
        queryClient.cancelQueries({ queryKey: countKey }),
      ]);
      const snapshots = queryClient.getQueriesData<NotificationList>({ queryKey: prefix });
      const count = queryClient.getQueryData<number>(countKey);
      const now = new Date().toISOString();
      let wasUnread = false;
      for (const [key, value] of snapshots) {
        if (!value?.data.some((n) => n.id === id && !n.read_at)) continue;
        wasUnread = true;
        queryClient.setQueryData<NotificationList>(key, {
          ...value,
          data: value.data.map((n) => (n.id === id ? { ...n, read_at: now } : n)),
          unreadCount: Math.max(0, value.unreadCount - 1),
        });
      }
      if (wasUnread && count !== undefined) queryClient.setQueryData<number>(countKey, Math.max(0, count - 1));
      return { snapshots, count };
    },
    onError: (err, _id, context) => {
      for (const [key, value] of context?.snapshots ?? []) queryClient.setQueryData(key, value);
      if (context?.count !== undefined) queryClient.setQueryData<number>(unreadCountKey(citizenId), context.count);
      toast.error(err.message);
    },
    onSettled: (_data, err) =>
      err
        ? refresh()
        : Promise.all([
            queryClient.invalidateQueries({ queryKey: notificationListPrefix(citizenId), refetchType: "none" }),
            queryClient.invalidateQueries({ queryKey: unreadCountKey(citizenId) }),
          ]),
  });

  const markAll = useMutation({
    mutationFn: markAllNotificationsRead,
    onSuccess: () => toast.success("Đã đánh dấu tất cả thông báo là đã đọc."),
    onError: (err) => toast.error(err.message),
    onSettled: refresh,
  });

  return { markRead, markAll };
}
