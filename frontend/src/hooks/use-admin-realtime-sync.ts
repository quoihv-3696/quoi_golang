"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useRef } from "react";
import { toast } from "sonner";

import { useRealtimeEvent } from "@/hooks/use-realtime-event";
import { UNSEEN_COUNT_QUERY_KEY } from "@/lib/admin-applications";
import { ADMIN_APPLICATIONS } from "@/lib/admin-paths";
import { CHAT_QUERY_KEY, CHAT_THREADS_KEY, CHAT_UNREAD_KEY } from "@/lib/admin-chat";
import { refreshNewestMessages, resyncMessageQueries } from "@/lib/chat-message-cache";

const RESYNC_JITTER_MS = 2_000;

// Đồng bộ dữ liệu quản trị theo sự kiện realtime. Polling của các badge (hồ sơ 30s, chat 60s) vẫn là đường dự phòng.
export function useAdminRealtimeSync() {
  const queryClient = useQueryClient();
  const router = useRouter();
  const timers = useRef(new Set<ReturnType<typeof setTimeout>>());

  // Tin chat mới: chỉ tải trang tin mới nhất của thread đó rồi ghép vào cache (không tải lại các trang cũ đã cuộn tới),
  // cùng danh sách thread và số chưa đọc (nội dung luôn lấy qua REST).
  useRealtimeEvent("chat.message.created", ({ thread_id }) => {
    void refreshNewestMessages(queryClient, thread_id);
    void queryClient.invalidateQueries({ queryKey: CHAT_THREADS_KEY });
    void queryClient.invalidateQueries({ queryKey: CHAT_UNREAD_KEY });
  });

  // Digest hồ sơ tồn đọng (#53): báo bằng toast kèm nút mở danh sách hồ sơ, làm mới badge hồ sơ chưa xem.
  useRealtimeEvent("digest.created", ({ total, stale_days }) => {
    toast.info(`Có ${total} hồ sơ tồn đọng quá ${stale_days} ngày`, {
      action: { label: "Xem hồ sơ", onClick: () => router.push(ADMIN_APPLICATIONS) },
    });
    void queryClient.invalidateQueries({ queryKey: UNSEEN_COUNT_QUERY_KEY });
  });

  // Điểm mở rộng: mỗi loại sự kiện mới chỉ cần thêm một useRealtimeEvent ở trên.
  const invalidateAll = useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: UNSEEN_COUNT_QUERY_KEY });
    // Tin nhắn: query đang mở làm mới trang mới nhất (giữ nháp / cuộn / trang cũ), query không ai xem thì bỏ. Các query chat
    // còn lại nhỏ nên invalidate như cũ; không đụng thread-ref (chỉ ghi bằng setQueryData).
    resyncMessageQueries(queryClient);
    void queryClient.invalidateQueries({ queryKey: CHAT_THREADS_KEY });
    void queryClient.invalidateQueries({ queryKey: CHAT_UNREAD_KEY });
    void queryClient.invalidateQueries({ queryKey: [...CHAT_QUERY_KEY, "contacts"] });
  }, [queryClient]);

  // resync / reconnected: trễ ngẫu nhiên 0-2s để nhiều tab không cùng dội API ngay khi gateway hồi phục.
  const invalidateSoon = useCallback(() => {
    const timer = setTimeout(() => {
      timers.current.delete(timer);
      invalidateAll();
    }, Math.random() * RESYNC_JITTER_MS);
    timers.current.add(timer);
  }, [invalidateAll]);
  useRealtimeEvent("resync", invalidateSoon);
  useRealtimeEvent("reconnected", invalidateSoon);

  useEffect(() => {
    const pending = timers.current;
    return () => {
      for (const timer of pending) clearTimeout(timer);
      pending.clear();
    };
  }, []);
}
